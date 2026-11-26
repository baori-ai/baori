FROM baori-runtime:latest
COPY .baori/plans /var/task/plans
COPY .baori/entries.json /var/task/entries.json
COPY .baori/tools.json /var/task/tools.json
USER 2000:2000
EXPOSE 4317
CMD [ "bootstrap" ]
