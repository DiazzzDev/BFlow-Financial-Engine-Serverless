FROM alpine:3.22

RUN apk add --no-cache pgbouncer

USER nobody

ENTRYPOINT ["pgbouncer"]
CMD ["-u", "nobody", "/etc/pgbouncer/pgbouncer.ini"]
