# One Dockerfile for every Go service of the shop. featuretrace.io/sdk comes
# from the Go module proxy like any other module.
#   docker build --build-arg APP=payments-api go-services

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG APP
RUN test -n "$APP" && CGO_ENABLED=0 go build -o /out/app "./cmd/$APP"

FROM alpine:3.22
WORKDIR /app
COPY --from=build /out/app /app/app
USER nobody
EXPOSE 3000
ENTRYPOINT ["/app/app"]
