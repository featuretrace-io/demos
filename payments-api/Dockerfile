# featuretrace.io/sdk comes from the Go module proxy like any other module.
#   docker build payments-api

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -o /out/payments-api .

FROM alpine:3.22
WORKDIR /app
COPY --from=build /out/payments-api /app/payments-api
USER nobody
EXPOSE 3000
ENTRYPOINT ["/app/payments-api"]
