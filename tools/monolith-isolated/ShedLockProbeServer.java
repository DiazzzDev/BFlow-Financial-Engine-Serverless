import bflow.common.scheduling.SchedulingErrorConfiguration;
import com.sun.net.httpserver.HttpExchange;
import com.sun.net.httpserver.HttpServer;
import java.io.IOException;
import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.time.Instant;
import java.util.Optional;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.Executors;
import java.util.concurrent.atomic.AtomicBoolean;
import javax.sql.DataSource;
import net.javacrumbs.shedlock.core.DefaultLockingTaskExecutor;
import net.javacrumbs.shedlock.core.LockConfiguration;
import net.javacrumbs.shedlock.core.LockProvider;
import net.javacrumbs.shedlock.core.SimpleLock;
import org.springframework.jdbc.datasource.DriverManagerDataSource;

/** Isolated interoperability probe using the monolith's actual lockProvider bean method. */
public final class ShedLockProbeServer {
    private static final ConcurrentHashMap<String, SimpleLock> held = new ConcurrentHashMap<>();
    private static LockProvider lockProvider;

    public static void main(String[] args) throws Exception {
        DataSource dataSource = new DriverManagerDataSource(
                System.getenv("JDBC_URL"),
                System.getenv("DB_USER"),
                System.getenv("DB_PASSWORD"));
        lockProvider = new SchedulingErrorConfiguration(null).lockProvider(dataSource);

        HttpServer server = HttpServer.create(new InetSocketAddress("0.0.0.0", 8081), 0);
        server.setExecutor(Executors.newCachedThreadPool());
        server.createContext("/health", exchange -> respond(exchange, 200, "ok"));
        server.createContext("/locks/", ShedLockProbeServer::lockRequest);
        server.createContext("/jobs/", ShedLockProbeServer::jobRequest);
        server.start();
    }

    private static void lockRequest(HttpExchange exchange) throws IOException {
        String lockName = exchange.getRequestURI().getPath().substring("/locks/".length());
        if (lockName.isBlank() || lockName.contains("/")) {
            respond(exchange, 400, "invalid lock name");
            return;
        }
        if ("POST".equals(exchange.getRequestMethod())) {
            Optional<SimpleLock> acquired = lockProvider.lock(lockConfiguration(lockName));
            if (acquired.isEmpty()) {
                respond(exchange, 409, "locked");
                return;
            }
            SimpleLock prior = held.putIfAbsent(lockName, acquired.get());
            if (prior != null) {
                acquired.get().unlock();
                respond(exchange, 409, "probe already owns lock");
                return;
            }
            respond(exchange, 201, "acquired");
            return;
        }
        if ("DELETE".equals(exchange.getRequestMethod())) {
            SimpleLock lock = held.remove(lockName);
            if (lock == null) {
                respond(exchange, 404, "probe does not own lock");
                return;
            }
            lock.unlock();
            respond(exchange, 204, "");
            return;
        }
        respond(exchange, 405, "method not allowed");
    }

    private static void jobRequest(HttpExchange exchange) throws IOException {
        String lockName = exchange.getRequestURI().getPath().substring("/jobs/".length());
        if (!"POST".equals(exchange.getRequestMethod()) || lockName.isBlank() || lockName.contains("/")) {
            respond(exchange, 400, "invalid job request");
            return;
        }
        AtomicBoolean executed = new AtomicBoolean(false);
        try {
            new DefaultLockingTaskExecutor(lockProvider).executeWithLock(
                    (Runnable) () -> executed.set(true), lockConfiguration(lockName));
        } catch (RuntimeException failure) {
            respond(exchange, 500, "ShedLock executor failed");
            return;
        }
        if (executed.get()) {
            respond(exchange, 200, "executed");
        } else {
            respond(exchange, 204, "");
        }
    }

    private static LockConfiguration lockConfiguration(String name) {
        return new LockConfiguration(Instant.now(), name, Duration.ofHours(1), Duration.ZERO);
    }

    private static void respond(HttpExchange exchange, int status, String body) throws IOException {
        byte[] bytes = body.getBytes(StandardCharsets.UTF_8);
        if (bytes.length > 0) {
            exchange.getResponseHeaders().set("Content-Type", "text/plain; charset=utf-8");
        }
        exchange.sendResponseHeaders(status, bytes.length == 0 ? -1 : bytes.length);
        if (bytes.length > 0) {
            exchange.getResponseBody().write(bytes);
        }
        exchange.close();
    }
}
