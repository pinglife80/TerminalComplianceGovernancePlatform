FROM maven:3.10.2-eclipse-temurin-27 AS build
WORKDIR /workspace
# 构建上下文为仓库根目录：规则 DSL Schema 位于 contracts/rules，供编译期资源拷贝使用。
COPY control-plane/pom.xml .
COPY control-plane/src ./src
COPY contracts/rules /contracts/rules
RUN mvn -B -q -DskipTests package

FROM eclipse-temurin:25-jre
RUN groupadd --system --gid 10001 app && useradd --system --uid 10001 --gid app --home-dir /app --shell /usr/sbin/nologin app
WORKDIR /app
COPY --from=build --chown=app:app /workspace/target/*.jar /app/app.jar
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["java", "-jar", "/app/app.jar"]
