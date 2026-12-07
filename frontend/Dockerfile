FROM node:22-alpine AS build

WORKDIR /app

COPY package.json package-lock.json ./
RUN npm ci

COPY . .

ARG VITE_API_BASE_URL=
ENV VITE_API_BASE_URL=${VITE_API_BASE_URL}

RUN npm run build

FROM nginx:1.27-alpine

ENV DOLLAR='$' \
    NGINX_TLS_MODE=http \
    APP_DOMAIN=_ \
    NGINX_SSL_CERTIFICATE=/etc/nginx/certs/fullchain.pem \
    NGINX_SSL_CERTIFICATE_KEY=/etc/nginx/certs/privkey.pem

COPY docker-entrypoint.d/10-select-template.sh /docker-entrypoint.d/10-select-template.sh
COPY nginx.http.conf.template /opt/devsms-nginx/default.http.conf.template
COPY nginx.https.conf.template /opt/devsms-nginx/default.https.conf.template
COPY --from=build /app/dist /usr/share/nginx/html

RUN chmod +x /docker-entrypoint.d/10-select-template.sh

EXPOSE 80 443

CMD ["nginx", "-g", "daemon off;"]
