import { type FormEvent, useState } from 'react';
import { type Reader, shop } from '../api';

export function SignInPage({ onSignIn }: { onSignIn: (reader: Reader) => void }) {
  const [problem, setProblem] = useState('');
  const [busy, setBusy] = useState(false);

  async function signIn(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = new FormData(e.currentTarget);
    setBusy(true);
    const got = await shop.signIn(String(form.get('email')), String(form.get('password')));
    setBusy(false);
    if (!got.ok) {
      setProblem(got.error);
      return;
    }
    onSignIn(got.data);
    location.hash = '#/';
  }

  return (
    <section className="narrow">
      <h1>Sign in</h1>
      <p className="quiet">
        Anybody at northline.example is a reader, with the password <code>northline</code>. ada, grace and katherine are gold.
      </p>
      <form className="pay" onSubmit={signIn}>
        <label>
          Email
          <input name="email" type="email" defaultValue="ada@northline.example" required />
        </label>
        <label>
          Password
          <input name="password" type="password" defaultValue="northline" required />
        </label>
        <button type="submit" disabled={busy}>
          {busy ? 'Signing in…' : 'Sign in'}
        </button>
        {problem ? (
          <p className="problem" role="alert">
            {problem}
          </p>
        ) : null}
      </form>
    </section>
  );
}
