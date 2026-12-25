package com.tcgp.controlplane.report;

import com.tcgp.controlplane.report.ReportDeliveryService.ReportDeliveryException;
import java.io.BufferedReader;
import java.io.BufferedWriter;
import java.io.IOException;
import java.io.InputStreamReader;
import java.io.OutputStreamWriter;
import java.net.InetSocketAddress;
import java.net.Socket;
import java.nio.charset.StandardCharsets;
import java.time.ZoneOffset;
import java.time.ZonedDateTime;
import java.time.format.DateTimeFormatter;
import java.util.Base64;
import java.util.List;
import java.util.UUID;
import javax.net.ssl.SNIHostName;
import javax.net.ssl.SSLContext;
import javax.net.ssl.SSLParameters;
import javax.net.ssl.SSLSocket;
import javax.net.ssl.SSLSocketFactory;

/**
 * 最小 SMTP 投递客户端（M3-08/FR-RPT-02）：支持 SSL / STARTTLS / NONE 与 AUTH LOGIN，
 * 只发送聚合报表内容；错误信息不包含 SMTP 地址、账号、口令或服务器响应正文。
 */
final class SmtpMailSender {

    private final SmtpSettings settings;

    SmtpMailSender(SmtpSettings settings) {
        this.settings = settings == null ? SmtpSettings.disabled() : settings;
    }

    void send(List<String> recipients, String subject, String body) {
        if (!settings.configured()) {
            throw new ReportDeliveryException("EMAIL SMTP 未配置");
        }
        if (!settings.valid()) {
            throw new ReportDeliveryException("EMAIL SMTP 配置非法");
        }
        if (recipients == null || recipients.isEmpty() || recipients.size() > 10) {
            throw new ReportDeliveryException("EMAIL 收件人无效");
        }
        for (String recipient : recipients) {
            if (!SmtpSettings.validAddress(recipient)) {
                throw new ReportDeliveryException("EMAIL 收件人无效");
            }
        }
        String message = buildMessage(recipients, subject, body);
        Socket socket = null;
        try {
            socket = openSocket();
            BufferedReader reader = reader(socket);
            BufferedWriter writer = writer(socket);
            expect(reader, 220, "smtp 连接失败");
            ehlo(writer, reader);
            if ("STARTTLS".equals(settings.tlsMode())) {
                command(writer, reader, "STARTTLS", 220, "smtp TLS 协商失败");
                socket = upgradeToTls(socket);
                reader = reader(socket);
                writer = writer(socket);
                ehlo(writer, reader);
            }
            if (!settings.username().isEmpty()) {
                command(writer, reader, "AUTH LOGIN", 334, "smtp 认证失败");
                command(writer, reader, encode(settings.username()), 334, "smtp 认证失败");
                command(writer, reader, encode(settings.password()), 235, "smtp 认证失败");
            }
            command(writer, reader, "MAIL FROM:<" + settings.from() + ">", 250, "smtp 发件人被拒绝");
            for (String recipient : recipients) {
                command(writer, reader, "RCPT TO:<" + recipient + ">", 250, 251, "smtp 收件人被拒绝");
            }
            command(writer, reader, "DATA", 354, "smtp DATA 被拒绝");
            writeData(writer, message);
            expect(reader, 250, "smtp 投递失败");
            try {
                command(writer, reader, "QUIT", 221, "smtp 退出失败");
            } catch (ReportDeliveryException ignored) {
                // QUIT 失败不影响投递结果。
            }
        } catch (ReportDeliveryException ex) {
            throw ex;
        } catch (IOException ex) {
            throw new ReportDeliveryException("smtp 不可达或超时");
        } finally {
            if (socket != null) {
                try {
                    socket.close();
                } catch (IOException ignored) {
                    // 忽略关闭异常。
                }
            }
        }
    }

    private void ehlo(BufferedWriter writer, BufferedReader reader) throws IOException {
        command(writer, reader, "EHLO tcgp.local", 250, "smtp 握手失败");
    }

    private Socket openSocket() throws IOException {
        if ("SSL".equals(settings.tlsMode())) {
            SSLSocket socket = (SSLSocket) SSLSocketFactory.getDefault().createSocket();
            socket.setSoTimeout(settings.timeoutMillis());
            socket.connect(new InetSocketAddress(settings.host(), settings.port()), settings.timeoutMillis());
            configureTls(socket);
            return socket;
        }
        Socket socket = new Socket();
        socket.setSoTimeout(settings.timeoutMillis());
        socket.connect(new InetSocketAddress(settings.host(), settings.port()), settings.timeoutMillis());
        return socket;
    }

    private Socket upgradeToTls(Socket socket) throws IOException {
        SSLSocketFactory factory = (SSLSocketFactory) SSLSocketFactory.getDefault();
        SSLSocket upgraded = (SSLSocket) factory.createSocket(
                socket, settings.host(), settings.port(), true);
        configureTls(upgraded);
        return upgraded;
    }

    private void configureTls(SSLSocket socket) throws IOException {
        SSLParameters parameters = socket.getSSLParameters();
        parameters.setEndpointIdentificationAlgorithm("HTTPS");
        if (!settings.host().isEmpty()) {
            parameters.setServerNames(List.of(new SNIHostName(settings.host())));
        }
        socket.setSSLParameters(parameters);
        socket.startHandshake();
    }

    private void command(
            BufferedWriter writer, BufferedReader reader, String command, int expected,
            String errorMessage) throws IOException {
        command(writer, reader, command, expected, -1, errorMessage);
    }

    private void command(
            BufferedWriter writer, BufferedReader reader, String command, int expected, int alternate,
            String errorMessage) throws IOException {
        writer.write(command);
        writer.write("\r\n");
        writer.flush();
        expect(reader, expected, alternate, errorMessage);
    }

    private void expect(BufferedReader reader, int expected, String errorMessage) throws IOException {
        expect(reader, expected, -1, errorMessage);
    }

    private void expect(
            BufferedReader reader, int expected, int alternate, String errorMessage) throws IOException {
        int code = readResponse(reader);
        if (code != expected && code != alternate) {
            throw new ReportDeliveryException(errorMessage);
        }
    }

    private int readResponse(BufferedReader reader) throws IOException {
        while (true) {
            String line = reader.readLine();
            if (line == null) {
                throw new ReportDeliveryException("smtp 连接中断");
            }
            if (line.length() < 3) {
                continue;
            }
            int code;
            try {
                code = Integer.parseInt(line.substring(0, 3));
            } catch (NumberFormatException ex) {
                throw new ReportDeliveryException("smtp 响应格式非法");
            }
            if (line.length() == 3 || line.charAt(3) != '-') {
                return code;
            }
        }
    }

    private void writeData(BufferedWriter writer, String message) throws IOException {
        String[] lines = message.split("\r\n");
        for (String line : lines) {
            if (line.startsWith(".")) {
                writer.write(".");
            }
            writer.write(line);
            writer.write("\r\n");
        }
        writer.write(".\r\n");
        writer.flush();
    }

    private String buildMessage(List<String> recipients, String subject, String body) {
        String messageId = "<" + UUID.randomUUID() + "@tcgp.local>";
        String date = DateTimeFormatter.RFC_1123_DATE_TIME
                .format(ZonedDateTime.now(ZoneOffset.UTC));
        StringBuilder builder = new StringBuilder();
        builder.append("From: <").append(settings.from()).append(">\r\n");
        builder.append("To: ");
        for (int index = 0; index < recipients.size(); index++) {
            if (index > 0) {
                builder.append(", ");
            }
            builder.append("<").append(recipients.get(index)).append(">");
        }
        builder.append("\r\n");
        builder.append("Subject: =?UTF-8?B?")
                .append(encode(subject))
                .append("?=\r\n");
        builder.append("Date: ").append(date).append("\r\n");
        builder.append("Message-ID: ").append(messageId).append("\r\n");
        builder.append("MIME-Version: 1.0\r\n");
        builder.append("Content-Type: text/plain; charset=UTF-8\r\n");
        builder.append("Content-Transfer-Encoding: base64\r\n\r\n");
        builder.append(encodeBody(body));
        return builder.toString();
    }

    private static String encode(String value) {
        return Base64.getEncoder().encodeToString(value.getBytes(StandardCharsets.UTF_8));
    }

    private static String encodeBody(String body) {
        String encoded = encode(body == null ? "" : body);
        StringBuilder builder = new StringBuilder();
        for (int index = 0; index < encoded.length(); index += 76) {
            int end = Math.min(index + 76, encoded.length());
            builder.append(encoded, index, end).append("\r\n");
        }
        return builder.toString();
    }

    private static BufferedReader reader(Socket socket) throws IOException {
        return new BufferedReader(new InputStreamReader(socket.getInputStream(), StandardCharsets.US_ASCII));
    }

    private static BufferedWriter writer(Socket socket) throws IOException {
        return new BufferedWriter(new OutputStreamWriter(socket.getOutputStream(), StandardCharsets.US_ASCII));
    }
}
