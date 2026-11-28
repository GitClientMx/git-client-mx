# De omgeving waarin scripts/queue-remote.sh de tests van de merge queue draait, op de thuisserver. Zoals de CI (.forgejo/workflows/ci.yml): node:24-trixie, met
# git 2.47 (de app vraagt minstens 2.40) en dezelfde Go en golangci-lint. Go en Node zitten er beide in, want het testcommando van de queue draait beide.
#
# Het script bouwt dit eenmalig op de server en tagt het met een hash van dit bestand: wijzig je het, dan komt er vanzelf een nieuwe image.
FROM golang:1.27-trixie AS go

FROM node:24-trixie

COPY --from=go /usr/local/go /usr/local/go
ENV PATH=/usr/local/go/bin:/usr/local/bin:$PATH

# Zoals de CI ("golangci-lint installeren"): via de Go-module en niet via het install.sh-script, dat veranderlijk is. De modulecache wordt gecontroleerd
# met go.sum en sum.golang.org. De versie is die van de CI en van .golangci.yml.
RUN CGO_ENABLED=0 GOBIN=/usr/local/bin go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 \
    && rm -rf /root/go /root/.cache

WORKDIR /work
