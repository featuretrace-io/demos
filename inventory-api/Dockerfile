# Build context is the workspace root, so the image can compile against
# the Go SDK in sdk-go.
#   docker build -f feature-trace-demo/inventory-api/Dockerfile .

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY sdk-go ./sdk-go
COPY feature-trace-demo/inventory-api ./feature-trace-demo/inventory-api
WORKDIR /src/feature-trace-demo/inventory-api
RUN go build -o /out/inventory-api .

FROM alpine:3.22
WORKDIR /app
COPY --from=build /out/inventory-api /app/inventory-api
USER nobody
EXPOSE 3000
ENTRYPOINT ["/app/inventory-api"]
