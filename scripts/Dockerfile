# The shoppers of docker compose --profile traffic. ./demo runs the same
# program on your machine.
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod *.go ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /demo .

FROM alpine:3.22
COPY --from=build /demo /usr/local/bin/demo
USER nobody
ENTRYPOINT ["demo"]
CMD ["traffic"]
