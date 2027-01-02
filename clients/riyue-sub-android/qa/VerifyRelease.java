package cc.riyuexy.subadmin;

import java.net.URI;
import java.nio.file.Files;
import java.nio.file.Paths;
import java.security.MessageDigest;
import java.security.cert.CertificateFactory;
import java.util.Base64;
import java.util.zip.ZipFile;

/** Offline test of the published signature and the exact package hash. */
public final class VerifyRelease {
    static void require(boolean b) { if(!b)throw new AssertionError(); }
    public static void main(String[] args)throws Exception {
        require(SitePolicy.document(URI.create("https://riyuexy.cc/login")));
        require(SitePolicy.document(URI.create("https://riyuexy.cc/admin/accounts?full=1")));
        require(!SitePolicy.document(URI.create("https://other.example/admin/accounts")));
        require(!SitePolicy.document(URI.create("https://riyuexy.cc:9010/admin/accounts")));
        require(!SitePolicy.document(URI.create("http://riyuexy.cc/admin/dashboard")));
        require(!SitePolicy.asset("/assets/../index.html"));
        require(!SitePolicy.asset("/api/v1/auth/login"));
        require(!SitePolicy.updateUrl(URI.create("https://riyuexy.cc/sub-app/../other.apk")));
        require(!SitePolicy.updateUrl(URI.create("https://riyuexy.cc/sub-app/beta.apk?query=1")));
        require(!SitePolicy.updateUrl(URI.create("https://other.example/sub-app/release.apk")));
        require(SitePolicy.updateUrl(URI.create(args[0])));
        try(ZipFile apk=new ZipFile(args[1])){
            apk.stream().map(e->e.getName()).filter(p->p.startsWith("assets/web/")&&!p.endsWith("index.html"))
                .forEach(p->require(SitePolicy.asset(p.substring("assets/web".length()))));
        }
        java.security.Signature verify=java.security.Signature.getInstance("SHA256withRSA");
        verify.initVerify(CertificateFactory.getInstance("X.509").generateCertificate(Files.newInputStream(Paths.get(args[2]))));
        byte[] payload=Base64.getDecoder().decode(args[3]);
        byte[] signature=Base64.getDecoder().decode(args[4]);
        verify.update(payload);require(verify.verify(signature));
        payload[0]^=1;verify.update(payload);require(!verify.verify(signature));
        StringBuilder hash=new StringBuilder();for(byte b:MessageDigest.getInstance("SHA-256").digest(Files.readAllBytes(Paths.get(args[1])))) hash.append(String.format("%02x",b&255));
        require(hash.toString().equals(args[5]));
        System.out.println("PASS: app origins, packaged assets, release policy, signature, modified manifest rejection and APK digest");
    }
}
