# c
FROM a:1 AS b
ARG V="one"
ENV X=1 Y='two'
WORKDIR /x
COPY --from=b a b
RUN set -e; \
    echo "three" $(ls); \
    if [ -n "$V" ]; then exit 1; fi
EXPOSE 80
CMD ["sh", "-c", "four"]
USER a
