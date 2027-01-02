package tt.landedtt.gateway

import com.sun.net.httpserver.HttpExchange
import java.io.IOException
import java.net.URI
import java.net.http.HttpClient
import java.net.http.HttpRequest
import java.net.http.HttpResponse
import java.net.http.HttpTimeoutException
import java.time.Duration

/** Forwards only the saved-quotes API, preserving the caller's private authorization header. */
class SavedQuotesProxy(private val cfg: Config) {
    data class Reply(val status: Int, val body: String)

    private val http = HttpClient.newBuilder()
        .connectTimeout(cfg.upstreamTimeout)
        .followRedirects(HttpClient.Redirect.NEVER)
        .build()

    fun forward(exchange: HttpExchange, method: String, path: String): Reply {
        val isCollection = path == BASE
        val match = ITEM.matchEntire(path)
        if (!isCollection && match == null) return error(404, "not found")
        val allowed = when {
            isCollection -> setOf("GET", "POST")
            match!!.groupValues[1].isNotEmpty() -> setOf("GET")
            else -> setOf("GET", "PATCH", "DELETE")
        }
        if (method !in allowed) {
            exchange.responseHeaders.set("Allow", (allowed + "OPTIONS").sorted().joinToString(", "))
            return error(405, "method not allowed")
        }
        val base = cfg.savedQuotesUrl ?: return error(503, "saved quotes are disabled")
        val auth = exchange.requestHeaders["Authorization"]
        if (auth == null || auth.size != 1 || !AUTH.matches(auth[0])) {
            exchange.responseHeaders.set("WWW-Authenticate", "Bearer")
            return error(401, "a private saved-quotes access key is required")
        }
        val query = exchange.requestURI.rawQuery
        if (query != null && query.length > 2048) return error(400, "query string too long")
        val body = exchange.requestBody.readNBytes(MAX_BODY + 1)
        if (body.size > MAX_BODY) return error(413, "request body too large")

        return try {
            val target = base.trimEnd('/') + path + if (query != null) "?$query" else ""
            val builder = HttpRequest.newBuilder(URI.create(target))
                .timeout(Duration.ofMillis(cfg.upstreamTimeout.toMillis()))
                .header("Accept", "application/json")
                .header("User-Agent", "landedtt-landed-quote-gateway")
                .header("Authorization", auth[0])
            for (name in listOf("Content-Type", "Idempotency-Key")) {
                val values = exchange.requestHeaders[name]
                if (values != null) {
                    if (values.size != 1) return error(400, "$name must appear once")
                    builder.header(name, values[0])
                }
            }
            exchange.responseHeaders.getFirst("X-Request-Id")?.let {
                if (it.all { c -> c.code in 32..126 }) builder.header("X-Request-Id", it)
            }
            builder.method(
                method,
                if (method == "POST" || method == "PATCH") HttpRequest.BodyPublishers.ofByteArray(body)
                else HttpRequest.BodyPublishers.noBody(),
            )
            val response = http.send(builder.build(), HttpResponse.BodyHandlers.ofByteArray())
            val data = response.body()
            val status = response.statusCode()
            if (data.size > MAX_RESPONSE) return error(502, "invalid response from saved quotes service")
            if (status == 204 && method == "DELETE") return Reply(204, "")
            if (status !in ALLOWED_STATUSES) return error(502, "invalid response from saved quotes service")
            val text = String(data, Charsets.UTF_8)
            if (Json.parseObject(text) == null) return error(502, "invalid response from saved quotes service")
            if (status == 201) {
                response.headers().firstValue("Location").orElse(null)?.let {
                    if (ITEM.matches(it)) exchange.responseHeaders.set("Location", it)
                }
            }
            for (name in listOf("Allow", "WWW-Authenticate")) {
                response.headers().firstValue(name).ifPresent { exchange.responseHeaders.set(name, it) }
            }
            Reply(status, text)
        } catch (_: HttpTimeoutException) {
            error(504, "saved quotes service timed out")
        } catch (_: InterruptedException) {
            Thread.currentThread().interrupt()
            error(503, "saved quotes service unavailable")
        } catch (_: IOException) {
            error(503, "saved quotes service unavailable")
        } catch (_: IllegalArgumentException) {
            error(400, "invalid saved quotes request")
        }
    }

    private fun error(status: Int, message: String) = Reply(status, Json.write(Json.obj("error" to message)))

    companion object {
        const val BASE = "/v1/saved-quotes"
        const val MAX_BODY = 16 * 1024
        // Fifty revisions of at most 16 KiB each can be returned by the history endpoint.
        const val MAX_RESPONSE = 2 * 1024 * 1024
        private val AUTH = Regex("^Bearer [0-9a-f]{64}$")
        private val ITEM = Regex("^/v1/saved-quotes/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}(/history)?$")
        private val ALLOWED_STATUSES = setOf(200, 201, 400, 401, 404, 405, 409, 413, 415, 503)

        fun matches(path: String) = path == BASE || path.startsWith("$BASE/")
    }
}
