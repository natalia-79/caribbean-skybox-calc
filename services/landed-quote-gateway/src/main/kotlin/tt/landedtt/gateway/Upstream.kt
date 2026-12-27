package tt.landedtt.gateway

import com.google.gson.JsonObject
import java.net.URI
import java.net.http.HttpClient
import java.net.http.HttpRequest
import java.net.http.HttpResponse
import java.time.Duration

/** Outcome of one upstream call. [status] is 0 when the service could not be reached. */
data class UpstreamResult(
    val service: String,
    val status: Int,
    val body: JsonObject?,
    val error: String?,
) {
    val ok: Boolean get() = status in 200..299 && body != null

    /** Human-readable reason suitable for a warning or error message. */
    fun reason(): String =
        when {
            status == 0 -> error ?: "unreachable"
            body == null -> "HTTP $status with a non-JSON response"
            else -> body.strOrNullSafe("error")?.let { "HTTP $status: $it" } ?: "HTTP $status"
        }

    private fun JsonObject.strOrNullSafe(key: String): String? =
        get(key)?.takeIf { it.isJsonPrimitive }?.asString
}

/** Minimal JSON-over-HTTP client for the LandedTT services. */
class UpstreamClient(private val timeout: Duration) {
    private val http: HttpClient = HttpClient.newBuilder()
        .connectTimeout(timeout)
        .followRedirects(HttpClient.Redirect.NEVER)
        .build()

    fun get(service: String, baseUrl: String, path: String, requestId: String? = null): UpstreamResult =
        send(service, request(baseUrl, path, requestId).GET().build())

    fun post(service: String, baseUrl: String, path: String, body: JsonObject, requestId: String? = null): UpstreamResult =
        send(
            service,
            request(baseUrl, path, requestId)
                .header("Content-Type", "application/json")
                .POST(HttpRequest.BodyPublishers.ofString(Json.write(body)))
                .build(),
        )

    private fun request(baseUrl: String, path: String, requestId: String?): HttpRequest.Builder {
        val b = HttpRequest.newBuilder(URI.create(baseUrl.trimEnd('/') + path))
            .timeout(timeout)
            .header("Accept", "application/json")
            .header("User-Agent", "landedtt-landed-quote-gateway")
        if (requestId != null) b.header("X-Request-Id", requestId)
        return b
    }

    private fun send(service: String, req: HttpRequest): UpstreamResult =
        try {
            val res = http.send(req, HttpResponse.BodyHandlers.ofString())
            UpstreamResult(service, res.statusCode(), Json.parseObject(res.body() ?: ""), null)
        } catch (e: java.net.http.HttpTimeoutException) {
            UpstreamResult(service, 0, null, "timed out after ${timeout.toMillis()} ms")
        } catch (e: InterruptedException) {
            Thread.currentThread().interrupt()
            UpstreamResult(service, 0, null, "interrupted")
        } catch (e: Exception) {
            UpstreamResult(service, 0, null, e.message ?: e::class.simpleName ?: "connection failed")
        }
}
