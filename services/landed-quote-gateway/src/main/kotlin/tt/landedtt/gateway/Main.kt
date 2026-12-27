package tt.landedtt.gateway

import java.net.URI
import java.net.http.HttpClient
import java.net.http.HttpRequest
import java.net.http.HttpResponse
import java.time.Duration
import java.util.concurrent.CountDownLatch
import kotlin.system.exitProcess

fun main(args: Array<String>) {
    val cfg = try {
        Config.fromEnv()
    } catch (e: IllegalArgumentException) {
        System.err.println("configuration error: ${e.message}")
        exitProcess(2)
    }

    // Container health probe: the runtime image has no curl, so the gateway probes itself.
    if (args.contains("--healthcheck")) {
        exitProcess(if (probe(cfg.port)) 0 else 1)
    }

    val server = GatewayServer(cfg)
    server.start()
    println("{\"level\":\"info\",\"msg\":\"landed-quote-gateway listening\",\"port\":${server.port},\"version\":\"${cfg.version}\"}")

    val done = CountDownLatch(1)
    Runtime.getRuntime().addShutdownHook(Thread {
        println("{\"level\":\"info\",\"msg\":\"shutting down\"}")
        server.stop()
        done.countDown()
    })
    done.await()
}

private fun probe(port: Int): Boolean =
    try {
        val client = HttpClient.newBuilder().connectTimeout(Duration.ofSeconds(2)).build()
        val req = HttpRequest.newBuilder(URI.create("http://127.0.0.1:$port/healthz")).timeout(Duration.ofSeconds(2)).GET().build()
        client.send(req, HttpResponse.BodyHandlers.discarding()).statusCode() == 200
    } catch (_: Exception) {
        false
    }
