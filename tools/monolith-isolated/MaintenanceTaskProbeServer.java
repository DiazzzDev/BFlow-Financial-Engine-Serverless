import com.sun.net.httpserver.HttpExchange;
import com.sun.net.httpserver.HttpServer;
import java.io.IOException;
import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.Delayed;
import java.util.concurrent.Executors;
import java.util.concurrent.ScheduledFuture;
import java.util.concurrent.TimeUnit;
import org.springframework.boot.WebApplicationType;
import org.springframework.boot.builder.SpringApplicationBuilder;
import org.springframework.context.ConfigurableApplicationContext;
import org.springframework.scheduling.TaskScheduler;

/** Test-only HTTP trigger for the monolith's real maintenance task beans. */
public final class MaintenanceTaskProbeServer {
    private static ConfigurableApplicationContext context;

    public static void main(String[] args) throws Exception {
        Class<?> application = Class.forName("bflow.BFlowApplication");
        context = new SpringApplicationBuilder(application)
                .web(WebApplicationType.NONE)
                .initializers(applicationContext -> applicationContext
                        .getBeanFactory()
                        .registerSingleton("taskScheduler", disabledScheduler()))
                .run(args);

        HttpServer server = HttpServer.create(new InetSocketAddress("0.0.0.0", 8082), 0);
        server.setExecutor(Executors.newCachedThreadPool());
        server.createContext("/health", exchange -> respond(exchange, 200, "ok"));
        server.createContext("/wallet-invitation-cleanup", exchange -> invoke(
                exchange,
                "bflow.wallet.scheduler.WalletInvitationCleanupTask",
                "expireOverdueInvitations"));
        server.createContext("/stored-file-cleanup", exchange -> invoke(
                exchange,
                "bflow.storage.scheduler.StoredFileCleanupTask",
                "purgeOrphanedFiles"));
        server.createContext("/flag-overdue-subscriptions", exchange -> invoke(
                exchange,
                "bflow.subscription.scheduler.SubscriptionRenewalScheduler",
                "flagOverdueSubscriptions"));
        server.createContext("/send-renewal-reminders", exchange -> invoke(
                exchange,
                "bflow.subscription.scheduler.SubscriptionRenewalScheduler",
                "sendRenewalReminders"));
        server.createContext("/reconcile-pending-subscriptions", exchange -> invoke(
                exchange,
                "bflow.subscription.scheduler.SubscriptionRenewalScheduler",
                "reconcilePending"));
        server.start();
    }

    private static TaskScheduler disabledScheduler() {
        return (TaskScheduler) java.lang.reflect.Proxy.newProxyInstance(
                TaskScheduler.class.getClassLoader(),
                new Class<?>[] {TaskScheduler.class},
                (proxy, method, arguments) -> {
                    if (method.getReturnType().isAssignableFrom(ScheduledFuture.class)) {
                        return new CancelledFuture();
                    }
                    if (method.getName().equals("toString")) {
                        return "disabled isolated scheduler";
                    }
                    if (method.getName().equals("hashCode")) {
                        return System.identityHashCode(proxy);
                    }
                    if (method.getName().equals("equals")) {
                        return proxy == arguments[0];
                    }
                    return null;
                });
    }

    private static void invoke(HttpExchange exchange, String beanName, String methodName)
            throws IOException {
        try {
            Class<?> beanType = Class.forName(beanName);
            Object bean = context.getBean(beanType);
            beanType.getMethod(methodName).invoke(bean);
            respond(exchange, 200, "executed");
        } catch (Exception error) {
            Throwable cause = error.getCause() == null ? error : error.getCause();
            respond(exchange, 500, cause.toString());
        }
    }

    private static void respond(HttpExchange exchange, int status, String body)
            throws IOException {
        byte[] bytes = body.getBytes(StandardCharsets.UTF_8);
        exchange.sendResponseHeaders(status, bytes.length);
        try (var output = exchange.getResponseBody()) {
            output.write(bytes);
        }
    }

    private static final class CancelledFuture implements ScheduledFuture<Object> {
        @Override
        public long getDelay(TimeUnit unit) {
            return 0;
        }

        @Override
        public int compareTo(Delayed other) {
            return 0;
        }

        @Override
        public boolean cancel(boolean mayInterruptIfRunning) {
            return true;
        }

        @Override
        public boolean isCancelled() {
            return true;
        }

        @Override
        public boolean isDone() {
            return true;
        }

        @Override
        public Object get() {
            return null;
        }

        @Override
        public Object get(long timeout, TimeUnit unit) {
            return null;
        }
    }
}
