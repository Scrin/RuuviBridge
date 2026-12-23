FROM golang:1.26-alpine as build

ARG VERSION="unknown-docker"

WORKDIR /src
COPY . ./
RUN module="$(go list -m)" && \
    go install -v -ldflags "-X ${module}/common/version.Version=${VERSION}" ./cmd/ruuvibridge

FROM alpine

COPY --from=build /go/bin/ruuvibridge /usr/local/bin/ruuvibridge

USER 1337:1337

CMD ["ruuvibridge"]
