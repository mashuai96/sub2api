package cc.riyuexy.subadmin;

import java.net.URI;
import java.util.Arrays;
import java.util.HashSet;
import java.util.Set;

final class SitePolicy {
    static final String ORIGIN = "https://riyuexy.cc";
    static final String HOME = ORIGIN + "/admin/dashboard";
    private static final Set<String> DOCUMENTS = new HashSet<>(Arrays.asList(
            "/", "/login", "/dashboard", "/admin/dashboard", "/admin/users", "/admin/accounts", "/admin/orders",
            "/admin/usage", "/admin/channels/monitor", "/admin/pelican-tests", "/monitor", "/mobile/more",
            "/mobile/settings", "/mobile/updates", "/mobile/access", "/mobile/site", "/forgot-password", "/reset-password"));
    static boolean sameOrigin(URI u) {
        return u != null && "https".equalsIgnoreCase(u.getScheme()) && "riyuexy.cc".equalsIgnoreCase(u.getHost())
                && u.getRawUserInfo() == null && (u.getPort() == -1 || u.getPort() == 443);
    }
    static boolean document(URI u) {
        if (!sameOrigin(u)) return false;
        String path = u.getRawPath();
        return path != null && (DOCUMENTS.contains(path) || path.matches("/legal/[a-zA-Z0-9_-]+"));
    }
    static boolean asset(String path) {
        return path != null && (path.equals("/mobile-icons.js") || path.equals("/logo.svg") || path.equals("/manifest.webmanifest") ||
                path.matches("/assets/[a-zA-Z0-9_-][a-zA-Z0-9._-]*\\.(js|css|svg|png|webp|ico|woff2?|ttf|wasm|jpg|jpeg|gif)"));
    }
    static boolean updateUrl(URI u) {
        return sameOrigin(u) && u.getRawPath()!=null && u.getRawPath().matches("/sub-app/[A-Za-z0-9_-][A-Za-z0-9_.-]*\\.apk")
                && u.getRawQuery()==null && u.getRawFragment()==null;
    }
    static URI parse(String value) {
        try {return URI.create(value);} catch (RuntimeException badUrl) {return null;}
    }
}
