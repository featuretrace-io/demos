# Build context is the workspace root, so the image can compile against
# the Go SDK in featuretrace.io-SDKs/go.
#   docker build -f demo/payments-api/Dockerfile .

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY featuretrace.io-SDKs/go ./featuretrace.io-SDKs/go
COPY demo/payments-api ./demo/payments-api
WORKDIR /src/demo/payments-api
RUN go build -o /out/payments-api .

FROM alpine:3.22
WORKDIR /app
COPY --from=build /out/payments-api /app/payments-api
USER nobody
EXPOSE 3000
ENTRYPOINT ["/app/payments-api"]
