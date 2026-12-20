FROM golang:1.26-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY docs ./docs
RUN CGO_ENABLED=0 go build -trimpath -o /local-llm-chat .
RUN mkdir /data

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /local-llm-chat /local-llm-chat
COPY --from=build --chown=10001:10001 /data /data
USER 10001:10001
ENTRYPOINT ["/local-llm-chat"]
