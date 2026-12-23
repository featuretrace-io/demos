// Command accounts-api signs readers in. Sessions live in Valkey. Anyone at
// northline.example has an account; the password is "northline".
package main

import (
	"context"
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"hash/fnv"
	"net/http"
	"strings"
	"time"

	"featuretrace.io/demo/shop/shopkit"
	"featuretrace.io/sdk"
	"github.com/redis/go-redis/v9"
)

const (
	domain      = "@northline.example"
	password    = "northline"
	sessionFor  = 30 * time.Minute
	maxWrong    = 5 // wrong passwords for one account before it locks
	lockedFor   = time.Minute
	slowDelay   = 1300 * time.Millisecond
	hashRounds  = 50_000
	tokenHeader = "x-session-token"
)

var (
	signIns = sdk.NewCounter("accounts.sign_ins", sdk.Unit("{attempt}"),
		sdk.Description("Attempts to sign in, by outcome: ok, wrong_password, locked or failed."))
	// Up and down: what a counter of sign-ins cannot say.
	signedIn = sdk.NewUpDownCounter("accounts.sessions.open", sdk.Unit("{session}"),
		sdk.Description("Sessions opened here and not signed out, by tier."))
)

// Gold readers buy a lot. The agent's policy keeps every trace that carries
// customer.tier=gold, whatever the feature.
var gold = map[string]bool{"ada": true, "grace": true, "katherine": true}

type session struct {
	Email string `json:"email"`
	Name  string `json:"name"`
	Tier  string `json:"tier"`
}

type server struct {
	log    *sdk.Logger
	faults *shopkit.Faults
	cache  *redis.Client
	stored []byte // the password, hashed
}

func main() {
	logger := sdk.NewLogger("accounts-api")
	stored, err := hash(password)
	if err != nil {
		panic(err)
	}
	s := &server{log: logger, faults: shopkit.NewFaults("outage", "slow"), cache: shopkit.OpenCache(), stored: stored}

	mux := http.NewServeMux()
	s.faults.Routes(mux, logger)
	mux.Handle("POST /sessions", sdk.Feature("account.sign-in", http.HandlerFunc(s.signIn)))
	mux.Handle("GET /sessions/current", sdk.Feature("account", http.HandlerFunc(s.current)))
	mux.Handle("DELETE /sessions/current", sdk.Feature("account.sign-out", http.HandlerFunc(s.signOut)))
	shopkit.Serve(logger, mux)
}

func (s *server) signIn(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := shopkit.Read(r, &in); err != nil || !strings.HasSuffix(strings.ToLower(in.Email), domain) {
		shopkit.Refuse(w, http.StatusBadRequest, "an email"+domain+" and a password are required")
		return
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	who := map[string]any{"user.id": shopkit.UserID(email)}
	outcome := func(name string) { signIns.Add(ctx, 1, sdk.Labels{"outcome": name}) }

	switch s.faults.Strikes("") {
	case "outage":
		s.fail(ctx, w, "session store refused the connection", errors.New("session store refused the connection"))
		outcome("failed")
		return
	case "slow":
		s.log.Warn(ctx, "password check is queued", map[string]any{"delay_ms": slowDelay.Milliseconds()})
		time.Sleep(slowDelay)
	}

	wrong, err := s.cache.Get(ctx, "wrong:"+email).Int()
	if err != nil && !errors.Is(err, redis.Nil) {
		s.fail(ctx, w, "cannot read the session store", err)
		outcome("failed")
		return
	}
	if wrong >= maxWrong {
		s.log.Warn(ctx, "account is locked", who)
		outcome("locked")
		w.Header().Set("Retry-After", "60")
		shopkit.Refuse(w, http.StatusTooManyRequests, "too many wrong passwords: try again in a minute")
		return
	}

	matches := false
	err = shopkit.Step(ctx, "check password", map[string]any{"hash.rounds": hashRounds}, func(context.Context) error {
		given, err := hash(in.Password)
		matches = err == nil && subtle.ConstantTimeCompare(given, s.stored) == 1
		return err
	})
	if err != nil || !matches {
		pipe := s.cache.TxPipeline()
		pipe.Incr(ctx, "wrong:"+email)
		pipe.Expire(ctx, "wrong:"+email, lockedFor)
		_, _ = pipe.Exec(ctx)
		s.log.Warn(ctx, "wrong password", who)
		outcome("wrong_password")
		shopkit.Refuse(w, http.StatusUnauthorized, "wrong email or password")
		return
	}

	opened := session{Email: email, Name: nameOf(email), Tier: tierOf(email)}
	token := shopkit.NewID() + shopkit.NewID()
	raw, _ := json.Marshal(opened)
	if err := s.cache.Set(ctx, "session:"+token, raw, sessionFor).Err(); err != nil {
		s.fail(ctx, w, "cannot write the session store", err)
		outcome("failed")
		return
	}
	who["customer.tier"] = opened.Tier
	s.log.Info(ctx, "signed in", who)
	outcome("ok")
	signedIn.Add(ctx, 1, sdk.Labels{"tier": opened.Tier})
	shopkit.WriteJSON(w, http.StatusCreated, map[string]string{
		"token": token, "email": opened.Email, "name": opened.Name, "tier": opened.Tier,
	})
}

// current says whose session a token is. orders-api asks it at checkout.
func (s *server) current(w http.ResponseWriter, r *http.Request) {
	if s.faults.Strikes("") == "outage" {
		s.fail(r.Context(), w, "session store refused the connection", errors.New("session store refused the connection"))
		return
	}
	found, ok, err := s.read(r)
	switch {
	case err != nil:
		s.fail(r.Context(), w, "cannot read the session store", err)
	case !ok:
		shopkit.Refuse(w, http.StatusUnauthorized, "not signed in")
	default:
		s.log.Info(r.Context(), "session read", map[string]any{"user.id": shopkit.UserID(found.Email), "customer.tier": found.Tier})
		shopkit.WriteJSON(w, http.StatusOK, found)
	}
}

func (s *server) signOut(w http.ResponseWriter, r *http.Request) {
	found, ok, err := s.read(r)
	if err == nil && ok {
		err = s.cache.Del(r.Context(), "session:"+r.Header.Get(tokenHeader)).Err()
	}
	if err != nil {
		s.fail(r.Context(), w, "cannot write the session store", err)
		return
	}
	if ok {
		signedIn.Add(r.Context(), -1, sdk.Labels{"tier": found.Tier})
	}
	shopkit.WriteJSON(w, http.StatusOK, map[string]bool{"signed_out": ok})
}

func (s *server) read(r *http.Request) (found session, ok bool, err error) {
	token := r.Header.Get(tokenHeader)
	if token == "" {
		return found, false, nil
	}
	raw, err := s.cache.Get(r.Context(), "session:"+token).Bytes()
	if errors.Is(err, redis.Nil) {
		return found, false, nil
	}
	if err != nil {
		return found, false, err
	}
	err = json.Unmarshal(raw, &found)
	return found, err == nil, err
}

func (s *server) fail(ctx context.Context, w http.ResponseWriter, what string, err error) {
	s.log.Error(ctx, what, map[string]any{"exception.type": "SessionStoreError", "exception.message": what, "reason": err.Error()})
	shopkit.Refuse(w, http.StatusServiceUnavailable, "sign-in is unavailable")
}

func hash(password string) ([]byte, error) {
	return pbkdf2.Key(sha256.New, password, []byte("northline books"), hashRounds, 32)
}

func nameOf(email string) string {
	name, _, _ := strings.Cut(email, "@")
	if name == "" {
		return "Reader"
	}
	return strings.ToUpper(name[:1]) + name[1:]
}

// tierOf: the readers named above and about one in ten others.
func tierOf(email string) string {
	name, _, _ := strings.Cut(email, "@")
	h := fnv.New32a()
	_, _ = h.Write([]byte(name))
	if gold[name] || h.Sum32()%10 == 0 {
		return "gold"
	}
	return "standard"
}
