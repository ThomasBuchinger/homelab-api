FROM cgr.dev/chainguard/node:latest AS ui
USER root

ADD ./ui/package.json ./ui/package-lock.json ./
RUN npm ci

ADD ./ui/public ./public
ADD ./ui/app ./app
ADD ./ui/tests ./tests
ADD ./ui/eslint.config.mjs ./ui/next.config.js ./ui/tsconfig.json ./ui/jest.config.js ./
ADD ./README.md ./
RUN npm run test
RUN npm run build

FROM golang:latest AS api
ENV CGO_ENABLED=0

WORKDIR /go/github.com/thomasbuchinger/homelab-api
ADD ./go.mod ./go.sum ./

ADD /geoip ./geoip
ADD ./cmd cmd/
ADD ./pkg pkg/
ADD ./README.md ./
RUN go get ./...
RUN go build ./cmd/homelab-api
RUN go build ./cmd/public-api
RUN go build ./cmd/syncthing-helper
RUN go build ./cmd/copy-geoip-for-envoy
RUN go build ./cmd/unraid-api
RUN go build ./cmd/matrix-helper
RUN go build ./cmd/keycloak-helper
RUN go test ./...

FROM gcr.io/distroless/static-debian13 AS app
ENV MODE=dev

WORKDIR /app
ENV GEOIP_DATABASE=/geoip/GeoLite2-City.mmdb

COPY /geoip /geoip
COPY --from=ui /app/out/ ui/out
COPY ./config/cve-sources.yaml /app/config/cve-sources.yaml
COPY --from=api /go/github.com/thomasbuchinger/homelab-api/homelab-api /app
COPY --from=api /go/github.com/thomasbuchinger/homelab-api/public-api /app
COPY --from=api /go/github.com/thomasbuchinger/homelab-api/syncthing-helper /app
COPY --from=api /go/github.com/thomasbuchinger/homelab-api/copy-geoip-for-envoy /app
COPY --from=api /go/github.com/thomasbuchinger/homelab-api/unraid-api /app
COPY --from=api /go/github.com/thomasbuchinger/homelab-api/matrix-helper /app
COPY --from=api /go/github.com/thomasbuchinger/homelab-api/keycloak-helper /app

ENTRYPOINT ["/app/homelab-api"]