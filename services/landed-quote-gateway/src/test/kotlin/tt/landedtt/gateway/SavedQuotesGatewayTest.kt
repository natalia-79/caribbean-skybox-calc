package tt.landedtt.gateway

import com.sun.net.httpserver.HttpServer
import tt.landedtt.gateway.Json.strOrNull
import java.net.InetSocketAddress
import java.net.URI
import java.net.http.HttpClient
import java.net.http.HttpRequest
import java.net.http.HttpResponse
import java.time.Duration
import java.util.concurrent.CopyOnWriteArrayList
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class SavedQuotesGatewayTest {
    private lateinit var upstream: HttpServer
    private lateinit var gateway: GatewayServer
    private val http = HttpClient.newHttpClient()
    private val received = CopyOnWriteArrayList<Map<String, String>>()
    private val auth = "Bearer " + "a".repeat(64)
    private val id = "11111111-1111-4111-8111-111111111111"
    @Volatile private var replyStatus = 200
    @Volatile private var replyBody = """{"ok":true}"""
    @Volatile private var delayMs = 0L

    private fun upstreamUrl() = "http://127.0.0.1:${upstream.address.port}"

    @BeforeTest
    fun setUp() {
        upstream = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        upstream.createContext("/") { ex ->
            received.add(mapOf(
                "method" to ex.requestMethod,
                "uri" to ex.requestURI.toString(),
                "body" to String(ex.requestBody.readAllBytes(), Charsets.UTF_8),
                "auth" to (ex.requestHeaders.getFirst("Authorization") ?: ""),
                "idempotency" to (ex.requestHeaders.getFirst("Idempotency-Key") ?: ""),
                "cookie" to (ex.requestHeaders.getFirst("Cookie") ?: ""),
                "contentType" to (ex.requestHeaders.getFirst("Content-Type") ?: ""),
                "requestId" to (ex.requestHeaders.getFirst("X-Request-Id") ?: ""),
            ))
            if (delayMs > 0) Thread.sleep(delayMs)
            try {
                ex.responseHeaders.set("Content-Type", "application/json")
                if (replyStatus == 204) {
                    ex.sendResponseHeaders(204, -1)
                    ex.close()
                } else {
                    if (replyStatus == 201) ex.responseHeaders.set("Location", "/v1/saved-quotes/$id")
                    if (replyStatus == 302) ex.responseHeaders.set("Location", "/redirected")
                    val bytes = replyBody.toByteArray()
                    ex.sendResponseHeaders(replyStatus, bytes.size.toLong())
                    ex.responseBody.use { it.write(bytes) }
                }
            } catch (_: Exception) {
                ex.close()
            }
        }
        upstream.start()
        gateway = GatewayServer(Config(port = 0, savedQuotesUrl = upstreamUrl(), upstreamTimeout = Duration.ofMillis(500)))
        gateway.start()
    }

    @AfterTest
    fun tearDown() {
        gateway.stop()
        upstream.stop(0)
    }

    private fun call(
        method: String,
        path: String,
        body: String? = null,
        authorization: String? = auth,
        target: GatewayServer = gateway,
        headers: Map<String, String> = emptyMap(),
    ): HttpResponse<String> {
        val b = HttpRequest.newBuilder(URI.create("http://127.0.0.1:${target.port}$path")).timeout(Duration.ofSeconds(10))
        if (authorization != null) b.header("Authorization", authorization)
        if (body != null) b.header("Content-Type", "application/json").method(method, HttpRequest.BodyPublishers.ofString(body))
        else b.method(method, HttpRequest.BodyPublishers.noBody())
        headers.forEach { (k, v) -> b.header(k, v) }
        return http.send(b.build(), HttpResponse.BodyHandlers.ofString())
    }

    @Test
    fun forwardsPrivateRequests() {
        replyStatus = 201
        val created = call("POST", "/v1/saved-quotes", """{"name":"Gift"}""", headers = mapOf(
            "Idempotency-Key" to "save-1", "X-Request-Id" to "request-1", "Cookie" to "private=1",
        ))
        assertEquals(201, created.statusCode())
        assertEquals("/v1/saved-quotes/$id", created.headers().firstValue("Location").get())
        assertEquals(auth, received[0]["auth"])
        assertEquals("save-1", received[0]["idempotency"])
        assertEquals("request-1", received[0]["requestId"])
        assertEquals("", received[0]["cookie"])
        assertEquals("application/json", received[0]["contentType"])
        assertEquals("""{"name":"Gift"}""", received[0]["body"])

        replyStatus = 200
        val get = call("GET", "/v1/saved-quotes?limit=5&q=cotton%20shirt")
        assertEquals(200, get.statusCode())
        assertEquals("no-store", get.headers().firstValue("Cache-Control").get())
        assertEquals("/v1/saved-quotes?limit=5&q=cotton%20shirt", received.last()["uri"])
        assertEquals(200, call("GET", "/v1/saved-quotes/$id/history").statusCode())
        assertEquals(200, call("PATCH", "/v1/saved-quotes/$id", """{"version":1,"name":"New"}""").statusCode())
        assertEquals("PATCH", received.last()["method"])
        replyStatus = 204
        val deleted = call("DELETE", "/v1/saved-quotes/$id?version=2")
        assertEquals(204, deleted.statusCode())
        assertEquals("", deleted.body())
    }

    @Test
    fun rejectsUnauthorizedAndUnsupportedRoutes() {
        assertEquals(401, call("GET", "/v1/saved-quotes", authorization = null).statusCode())
        assertEquals(401, call("GET", "/v1/saved-quotes", authorization = "Bearer invalid").statusCode())
        val badMethod = call("PUT", "/v1/saved-quotes/$id", "{}")
        assertEquals(405, badMethod.statusCode())
        assertTrue(badMethod.headers().firstValue("Allow").get().contains("PATCH"))
        assertEquals(405, call("DELETE", "/v1/saved-quotes/$id/history").statusCode())
        assertEquals(404, call("GET", "/v1/saved-quotes/not-an-id").statusCode())
        assertEquals(404, call("GET", "/v1/saved-quotes/$id/admin").statusCode())
        assertEquals(413, call("POST", "/v1/saved-quotes", "x".repeat(SavedQuotesProxy.MAX_BODY + 1)).statusCode())
        assertTrue(received.isEmpty())
    }

    @Test
    fun preservesServiceErrorsAndMapsUpstreamFailures() {
        replyStatus = 409
        replyBody = """{"error":"saved quote changed"}"""
        val conflict = call("PATCH", "/v1/saved-quotes/$id", """{"version":1}""")
        assertEquals(409, conflict.statusCode())
        assertEquals("saved quote changed", Json.parseObject(conflict.body())!!.strOrNull("error"))

        replyStatus = 500
        replyBody = "internal database details"
        val failed = call("GET", "/v1/saved-quotes")
        assertEquals(502, failed.statusCode())
        assertFalse(failed.body().contains("database details"))

        replyStatus = 302
        assertEquals(502, call("GET", "/v1/saved-quotes").statusCode())

        replyStatus = 200
        assertEquals(502, call("GET", "/v1/saved-quotes").statusCode())

        val metrics = call("GET", "/metrics").body()
        assertFalse(metrics.contains(auth))
        gateway.stop()
        upstream.stop(0)
        gateway = GatewayServer(Config(port = 0, savedQuotesUrl = upstreamUrl(), upstreamTimeout = Duration.ofMillis(200)))
        gateway.start()
        assertEquals(503, call("GET", "/v1/saved-quotes").statusCode())
    }

    @Test
    fun handlesTimeoutAndDisabledService() {
        delayMs = 1000
        assertEquals(504, call("GET", "/v1/saved-quotes").statusCode())
        val disabled = GatewayServer(Config(port = 0, savedQuotesUrl = null))
        disabled.start()
        try {
            assertEquals(503, call("GET", "/v1/saved-quotes", target = disabled).statusCode())
        } finally {
            disabled.stop()
        }
        assertEquals("http://localhost:8087", Config.fromEnv(emptyMap()).savedQuotesUrl)
        assertNull(Config.fromEnv(mapOf("SAVED_QUOTES_URL" to "off")).savedQuotesUrl)
        assertEquals("http://saved:8087", Config.fromEnv(mapOf("SAVED_QUOTES_URL" to "http://saved:8087/")).savedQuotesUrl)
    }

    @Test
    fun preflightAllowsPrivateQuoteHeaders() {
        val response = call("OPTIONS", "/v1/saved-quotes", authorization = null, headers = mapOf(
            "Origin" to "https://landedtt.example", "Access-Control-Request-Method" to "PATCH",
        ))
        assertEquals(204, response.statusCode())
        val methods = response.headers().firstValue("Access-Control-Allow-Methods").get()
        assertTrue(methods.contains("PATCH") && methods.contains("DELETE"))
        val headers = response.headers().firstValue("Access-Control-Allow-Headers").get()
        assertTrue(headers.contains("Authorization") && headers.contains("Idempotency-Key"))
    }
}
