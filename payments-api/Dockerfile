# Build context is the workspace root, so the image can compile against
# the Go SDK in sdk-go.
#   docker build -f feature-trace-demo/payments-api/Dockerfile .

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY sdk-go ./sdk-go
COPY feature-trace-demo/payments-api ./feature-trace-demo/payments-api
WORKDIR /src/feature-trace-demo/payments-api
RUN go build -o /out/payments-api .

FROM alpine:3.22
WORKDIR /app
COPY --from=build /out/payments-api /app/payments-api
USER nobody
EXPOSE 3000
ENTRYPOINT ["/app/payments-api"]
