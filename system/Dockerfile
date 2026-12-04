FROM golang:1.26 AS build
ARG SERVICE
WORKDIR /src
COPY . .
RUN cd ${SERVICE} && CGO_ENABLED=0 go build -trimpath -o /out/server .

FROM gcr.io/distroless/static-debian12
COPY --from=build /out/server /server
ENTRYPOINT ["/server"]
