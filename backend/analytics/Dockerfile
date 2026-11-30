# The Cloud Run image of cmd/bento-reports. From backend/analytics/:
#
#   docker build -t europe-docker.pkg.dev/PROJECT/bento/bento-reports:TAG .
FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /bento-reports ./cmd/bento-reports

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /bento-reports /bento-reports
ENTRYPOINT ["/bento-reports"]
