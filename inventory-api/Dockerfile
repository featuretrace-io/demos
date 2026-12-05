# Build context is the workspace root, so the image can compile against
# the Go SDK in featuretrace.io-SDKs/go.
#   docker build -f demo/inventory-api/Dockerfile .

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY featuretrace.io-SDKs/go ./featuretrace.io-SDKs/go
COPY demo/inventory-api ./demo/inventory-api
WORKDIR /src/demo/inventory-api
RUN go build -o /out/inventory-api .

FROM alpine:3.22
WORKDIR /app
COPY --from=build /out/inventory-api /app/inventory-api
USER nobody
EXPOSE 3000
ENTRYPOINT ["/app/inventory-api"]
