FROM golang:1.25.5-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG SERVICE=app
ARG TARGETARCH
RUN case "$SERVICE" in app|history|analyzer|local-init) ;; *) exit 1 ;; esac && \
    CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH:-amd64} go build -trimpath -tags lambda.norpc -o /out/bootstrap ./cmd/$SERVICE

FROM public.ecr.aws/lambda/provided:al2023 AS runtime
COPY --from=build /out/bootstrap /var/task/bootstrap
ENTRYPOINT ["/var/task/bootstrap"]
