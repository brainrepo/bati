FROM node:22-alpine
WORKDIR /app
# app dir owned by node: compose watch syncs files as the container user
RUN chown node:node /app
USER node
COPY --chown=node:node package*.json ./
RUN npm install --omit=dev
COPY --chown=node:node . .
# named volume inherits this ownership on first mount
RUN mkdir -p uploads
EXPOSE 3000
CMD ["node", "index.js"]
