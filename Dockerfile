# syntax=docker/dockerfile:1

# Beide Bau-Stufen laufen auf der Architektur des Bau-Rechners. Go übersetzt für die
# Zielarchitektur, daher ist für arm64 keine langsame Emulation nötig.
# Die Prüfsummen halten fest, was geprüft wurde. Erneuern: docker buildx imagetools inspect <Image>
FROM --platform=$BUILDPLATFORM node:26-alpine@sha256:5f34ae846dc28d3666d2929d94301a3cf79ca946c36f467525ee869dfb171e33 AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --ignore-scripts
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY web/embed.go web/
COPY web/messages/ web/messages/
COPY --from=web /src/web/build web/build
ARG TARGETOS TARGETARCH VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /out/racklore ./cmd/racklore \
    && mkdir /out/data

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=build /out/racklore /usr/local/bin/racklore
# BSD-2 verlangt den Lizenztext der Herstellerliste auch bei der Weitergabe als Programm.
COPY --from=build /src/internal/discovery/vendors/LICENSE /licenses/oui-data.txt
# Ein neues Named Volume übernimmt diesen Eigentümer.
COPY --from=build --chown=65532:65532 /out/data /data
USER 65532:65532
VOLUME /data
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --start-interval=1s \
    CMD ["/usr/local/bin/racklore", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/racklore"]
CMD ["serve"]
