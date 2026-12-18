package com.tcgp.controlplane.rule;

import java.net.InetAddress;
import java.net.UnknownHostException;
import java.util.Optional;
import java.util.regex.Pattern;

/**
 * CIDR 解析与匹配，仅接受字面量 IPv4/IPv6，禁止触发 DNS 解析。
 */
final class RuleCidr {

    private static final Pattern IPV4 = Pattern.compile("^(\\d{1,3}\\.){3}\\d{1,3}$");
    private static final Pattern IPV6 = Pattern.compile("^[0-9a-fA-F:]+$");

    private RuleCidr() {
    }

    static boolean isValid(String cidr) {
        return parseCidr(cidr) != null;
    }

    static boolean isLiteral(String ip) {
        return parseLiteral(ip) != null;
    }

    static boolean contains(String ip, String cidr) {
        Cidr parsed = parseCidr(cidr);
        InetAddress address = parseLiteral(ip);
        if (parsed == null || address == null) {
            return false;
        }
        byte[] network = parsed.network().getAddress();
        byte[] candidate = address.getAddress();
        if (network.length != candidate.length) {
            return false;
        }
        int prefix = parsed.prefix();
        int fullBytes = prefix / 8;
        int remainingBits = prefix % 8;
        for (int i = 0; i < fullBytes; i++) {
            if (network[i] != candidate[i]) {
                return false;
            }
        }
        if (remainingBits == 0) {
            return true;
        }
        int mask = 0xFF << (8 - remainingBits);
        return (network[fullBytes] & mask) == (candidate[fullBytes] & mask);
    }

    private static Cidr parseCidr(String cidr) {
        if (cidr == null) {
            return null;
        }
        int slash = cidr.indexOf('/');
        if (slash <= 0 || slash == cidr.length() - 1 || cidr.indexOf('/', slash + 1) >= 0) {
            return null;
        }
        String addressPart = cidr.substring(0, slash);
        InetAddress network = parseLiteral(addressPart);
        if (network == null) {
            return null;
        }
        int prefix;
        try {
            prefix = Integer.parseInt(cidr.substring(slash + 1));
        } catch (NumberFormatException ex) {
            return null;
        }
        int maxPrefix = network.getAddress().length * 8;
        if (prefix < 0 || prefix > maxPrefix) {
            return null;
        }
        return new Cidr(network, prefix);
    }

    private static InetAddress parseLiteral(String value) {
        if (value == null) {
            return null;
        }
        boolean ipv4 = IPV4.matcher(value).matches();
        boolean ipv6 = value.indexOf(':') > 0 && IPV6.matcher(value).matches();
        if (!ipv4 && !ipv6) {
            return null;
        }
        if (ipv4) {
            for (String part : value.split("\\.")) {
                if (Integer.parseInt(part) > 255) {
                    return null;
                }
            }
        }
        try {
            return InetAddress.getByName(value);
        } catch (UnknownHostException ex) {
            return null;
        }
    }

    private record Cidr(InetAddress network, int prefix) {
    }
}
