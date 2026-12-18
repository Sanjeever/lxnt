FROM scratch
COPY --chown=1000:1000 --chmod=0555 hello /hello
USER 1000:1000
ENTRYPOINT ["/hello"]
