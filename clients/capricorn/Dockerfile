FROM node:22-alpine AS build

RUN apk add --no-cache git

WORKDIR /app

COPY package*.json ./

RUN npm ci --include=optional \
    && TS_PACKAGE="@typescript/typescript-$(node -p 'process.platform + "-" + process.arch')" \
    && TS_VERSION="$(node -p 'require("./node_modules/typescript/package.json").version')" \
    && npm install --no-save "${TS_PACKAGE}@${TS_VERSION}"

COPY . .

RUN npm run build

FROM nginx:alpine

COPY nginx.conf /etc/nginx/conf.d/default.conf

COPY --from=build /app/dist /usr/share/nginx/html

RUN nginx -t

EXPOSE 8080

CMD ["nginx", "-g", "daemon off;"]