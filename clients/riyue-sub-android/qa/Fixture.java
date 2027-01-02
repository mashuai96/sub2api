package cc.riyuexy.subadmin.qa;
import java.io.ByteArrayInputStream;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.util.Collections;
import android.webkit.*;

/** Separate test application, no network and no valid credentials. */
final class Fixture {
    static final String USER="{\"id\":777,\"username\":\"演示管理员\",\"role\":\"admin\",\"email\":\"admin@example.invalid\",\"balance\":28.50,\"status\":\"active\",\"concurrency\":12,\"current_concurrency\":2}";
    static final String ACCT="{\"id\":42,\"name\":\"演示通道\",\"type\":\"apikey\",\"platform\":\"openai\",\"status\":\"active\",\"priority\":3,\"concurrency\":100,\"current_concurrency\":12,\"schedulable\":true,\"group_ids\":[7],\"credentials\":{},\"extra\":{}}";
    static final String ORDER="{\"id\":84,\"user_id\":777,\"out_trade_no\":\"TEST-84\",\"order_type\":\"balance\",\"status\":\"PENDING\",\"amount\":30,\"pay_amount\":50,\"currency\":\"CNY\",\"user_email\":\"shop@example.invalid\",\"payment_type\":\"alipay\",\"created_at\":\"2027-01-02T00:00:00Z\"}";
    static final String USAGE="{\"id\":44,\"user_id\":777,\"user\":"+USER+",\"request_id\":\"test-req\",\"model\":\"fixture-mini\",\"actual_cost\":0.041,\"total_cost\":0.88,\"account_stats_cost\":0.2,\"account_rate_multiplier\":0.15,\"input_tokens\":200,\"output_tokens\":433,\"cache_read_tokens\":800,\"cache_creation_tokens\":0,\"duration_ms\":1355,\"created_at\":\"2027-01-02T08:43:00Z\"}";
    static final String PLAN="{\"id\":9,\"group_id\":7,\"group_name\":\"示例组\",\"model_id\":\"fixture-mini\",\"cron_expression\":\"0 0 * * *\",\"group_status\":\"active\",\"enabled\":true,\"today_cost_usd\":0.03,\"pelican_config\":{\"prompt\":\"Test\",\"reasoning_effort\":\"high\",\"parallel_count\":1}}";
    static String page(String item){return "{\"items\":["+item+"],\"total\":1,\"pages\":1,\"page_size\":20,\"page\":1}";}
    static WebResourceResponse response(URI uri,WebResourceRequest req){
        String path=uri.getPath().replace("/api/v1/","");
        int status=200;String data="{}";
        if(path.startsWith("admin/")&&!"Bearer fixture-session".equals(req.getRequestHeaders().get("Authorization")))status=401;
        if(path.equals("settings/public"))data="{\"site_name\":\"日月 AI 测试\",\"version\":\"fixture-MS100\",\"payment_enabled\":true,\"login_agreement_enabled\":false,\"turnstile_enabled\":false,\"channel_monitor_enabled\":true,\"channel_monitor_mode\":\"v2\",\"subscription_enabled\":false,\"support_ticket_enabled\":false}";
        if(path.equals("auth/login"))data="{\"requires_2fa\":true,\"temp_token\":\"fixture\",\"user_email_masked\":\"a***@example.invalid\"}";
        if(path.equals("auth/login/2fa"))data="{\"user\":"+USER+",\"access_token\":\"fixture-session\",\"refresh_token\":\"fixture-refresh\",\"expires_in\":3600}";
        if(path.equals("auth/me"))data=USER;
        if(path.equals("admin/compliance"))data="{\"required\":false}";
        if(path.equals("admin/dashboard/snapshot-v2"))data="{\"generated_at\":\"2027-01-02T00:00:00Z\",\"stats\":{\"total_api_keys\":123,\"total_accounts\":1,\"normal_accounts\":1,\"today_requests\":112233,\"total_users\":3912,\"today_tokens\":12200000,\"total_tokens\":195000000,\"rpm\":410,\"tpm\":8200000,\"average_duration_ms\":9220,\"today_actual_cost\":118.52,\"today_account_cost\":80.4},\"models\":[{\"model\":\"fixture-mini\",\"requests\":53},{\"model\":\"fixture-pro\",\"requests\":24}],\"trend\":[{\"date\":\"00\",\"requests\":32,\"total_tokens\":4000},{\"date\":\"01\",\"requests\":45,\"total_tokens\":8100}]}";
        if(path.equals("admin/dashboard/users-ranking"))data="{\"ranking\":[{\"email\":\"user@example.invalid\",\"user_id\":777,\"actual_cost\":2}]}";
        if(path.equals("admin/accounts/concurrency-summary"))data="{\"current_concurrency\":12}";
        if(path.equals("admin/payment/dashboard"))data="{\"today_amount\":{\"CNY\":525.8}}";
        if(path.equals("admin/accounts"))data=page(ACCT);
        if(path.equals("admin/accounts/42"))data=ACCT;
        if(path.equals("admin/accounts/today-stats/batch"))data="{\"stats\":{\"42\":{\"cost\":4.5,\"requests\":123}}}";
        if(path.equals("admin/groups/all"))data="[{\"id\":7,\"name\":\"示例组\",\"platform\":\"openai\",\"status\":\"active\"}]";
        if(path.equals("admin/proxies/all"))data="[]";
        if(path.equals("admin/users"))data=page(USER);
        if(path.equals("admin/users/777"))data=USER;
        if(path.equals("admin/dashboard/users-usage"))data="{\"stats\":{\"777\":{\"today_actual_cost\":1.2,\"total_actual_cost\":5}}}";
        if(path.equals("admin/payment/orders"))data=page(ORDER);
        if(path.equals("admin/payment/orders/84"))data=ORDER;
        if(path.equals("admin/usage"))data=page(USAGE);
        if(path.equals("admin/channel-monitor-v2/matrix"))data="{\"coverage\":{\"bucket_seconds\":300,\"data_through\":\"2027-01-02T00:00:00Z\"},\"items\":[{\"platform\":\"openai\",\"group_name\":\"示例组\",\"metrics\":{\"request_count\":100,\"success_requests\":98,\"error_requests\":2,\"error_rate\":0.02,\"ttft\":{\"avg_ms\":1202},\"cache_rate\":0.82},\"health\":{\"overall\":\"healthy\"},\"buckets\":[]}]}";
        if(path.equals("admin/pelican-group-tests"))data="["+PLAN+"]";
        if(path.equals("admin/pelican-group-test-results"))data=page("{\"id\":3,\"plan_id\":9,\"group_id\":7,\"status\":\"success\",\"cost_usd\":0.0245}");
        if(path.equals("admin/pelican-group-test-results/3"))data="{\"response_text\":\"<svg width='80' height='90'><circle cx='40' cy='45' r='30' fill='green'/></svg>\"}";
        if(path.equals("announcements")||path.equals("subscriptions/active"))data="[]";
        if(path.endsWith("/schedulable")||path.endsWith("/balance")){status=401;android.util.Log.i("RiyueQA","one-write-"+path);}
        android.util.Log.i("RiyueQA",req.getMethod()+" "+path+" "+status);
        String json="{\"code\":"+(status==200?0:status)+",\"message\":\"fixture\",\"data\":"+data+"}";
        return new WebResourceResponse("application/json","utf-8",status,status==200?"OK":"Unauthorized",Collections.emptyMap(),new ByteArrayInputStream(json.getBytes(StandardCharsets.UTF_8)));
    }
}
