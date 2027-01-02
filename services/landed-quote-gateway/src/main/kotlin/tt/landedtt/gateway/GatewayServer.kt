package tt.landedtt.gateway

import com.google.gson.JsonObject
import com.sun.net.httpserver.HttpExchange
import com.sun.net.httpserver.HttpServer
import tt.landedtt.gateway.Json.strOrNull
import java.net.InetSocketAddress
import java.time.Instant
import java.util.UUID
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.ExecutorService
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicLong
import java.util.logging.Logger

/** HTTP front end for the landed-quote gateway. */
class GatewayServer(
    private val cfg: Config,
    private val client: UpstreamClient = UpstreamClient(cfg.upstreamTimeout),
    port: Int = cfg.port,
) {
    private val log = Logger.getLogger("landed-quote-gateway")
    private val workers: ExecutorService = Executors.newFixedThreadPool(16)
    private val upstreamPool: ExecutorService = Executors.newFixedThreadPool(16)
    private val server: HttpServer = HttpServer.create(InetSocketAddress(port), 64)
    private val service = QuoteService(cfg, client, upstreamPool)
    private val savedQuotes = SavedQuotesProxy(cfg)
    private val started = Instant.now()

    private val requests = ConcurrentHashMap<String, AtomicLong>()
    private val errors = AtomicLong()
    private val quotes = AtomicLong()
    private val durationSumMs = AtomicLong()

    val port: Int get() = server.address.port

    init {
        server.executor = workers
        server.createContext("/") { exchange -> handle(exchange) }
    }

    fun start() = server.start()

    fun stop() {
        server.stop(2)
        workers.shutdown()
        upstreamPool.shutdown()
        workers.awaitTermination(5, TimeUnit.SECONDS)
    }

    private fun handle(exchange: HttpExchange) {
        val start = System.nanoTime()
        val requestId = exchange.requestHeaders.getFirst("X-Request-Id")?.takeIf { it.isNotBlank() && it.length <= 100 }
            ?: UUID.randomUUID().toString()
        exchange.responseHeaders.set("X-Request-Id", requestId)
        applyCors(exchange)
        val method = exchange.requestMethod.uppercase()
        val path = exchange.requestURI.path.trimEnd('/').ifEmpty { "/" }
        var status = 500
        try {
            if (method == "OPTIONS") {
                status = 204
                exchange.sendResponseHeaders(204, -1)
                return
            }
            if (SavedQuotesProxy.matches(path) && method != "OPTIONS") {
                val reply = savedQuotes.forward(exchange, method, path)
                status = reply.status
                if (status == 204) {
                    exchange.responseHeaders.set("Cache-Control", "no-store")
                    exchange.sendResponseHeaders(204, -1)
                } else {
                    respond(exchange, status, reply.body)
                }
                return
            }
            status = when (path) {
                "/healthz" -> ifAllowed(exchange, method, setOf("GET", "HEAD")) { health() }
                "/readyz" -> ifAllowed(exchange, method, setOf("GET", "HEAD")) { ready() }
                "/metrics" -> ifAllowed(exchange, method, setOf("GET", "HEAD")) { metrics() }
                "/" -> ifAllowed(exchange, method, setOf("GET", "HEAD")) { index() }
                "/v1/landed-quote" -> ifAllowed(exchange, method, setOf("POST")) { landedQuote(exchange, requestId) }
                else -> respond(exchange, 404, QuoteService.error(404, "not found", requestId).body)
            }
        } catch (e: Exception) {
            log.warning("{\"level\":\"error\",\"msg\":\"unhandled error\",\"error\":\"${e.message}\",\"request_id\":\"$requestId\"}")
            status = 500
            runCatching { respond(exchange, 500, QuoteService.error(500, "internal error", requestId).body) }
        } finally {
            val route = if (path in ROUTES) path else if (SavedQuotesProxy.matches(path)) SavedQuotesProxy.BASE else "other"
            requests.computeIfAbsent("$method $route $status") { AtomicLong() }.incrementAndGet()
            if (status >= 400) errors.incrementAndGet()
            durationSumMs.addAndGet((System.nanoTime() - start) / 1_000_000)
            exchange.close()
        }
    }

    private fun ifAllowed(exchange: HttpExchange, method: String, allowed: Set<String>, handler: () -> Pair<Int, Pair<String, String>>): Int {
        if (method !in allowed) {
            exchange.responseHeaders.set("Allow", (allowed + "OPTIONS").sorted().joinToString(", "))
            return respond(exchange, 405, Json.obj("error" to "method not allowed"))
        }
        val (status, payload) = handler()
        return respond(exchange, status, payload.first, payload.second, head = method == "HEAD")
    }

    private fun json(status: Int, body: JsonObject): Pair<Int, Pair<String, String>> =
        status to (Json.write(body) to "application/json; charset=utf-8")

    private fun health() = json(200, Json.obj("status" to "ok", "service" to "landed-quote-gateway", "version" to cfg.version))

    private fun ready(): Pair<Int, Pair<String, String>> {
        val checks = listOf(
            Triple("rate-engine", cfg.rateEngineUrl, true),
            Triple("tariff-matcher", cfg.tariffMatcherUrl, false),
            Triple("fx-audit", cfg.fxAuditUrl, false),
            Triple("freight-quotes", cfg.freightQuotesUrl, false),
        )
        val futures = checks.map { (name, url, _) ->
            java.util.concurrent.CompletableFuture.supplyAsync({ client.get(name, url, "/healthz") }, upstreamPool)
        }
        val upstreams = JsonObject()
        var requiredDown = false
        var anyDown = false
        checks.forEachIndexed { i, (name, _, required) ->
            val r = futures[i].join()
            val up = r.ok
            upstreams.add(name, Json.obj("status" to if (up) "up" else "down", "required" to required,
                "detail" to if (up) null else r.reason()))
            if (!up) {
                anyDown = true
                if (required) requiredDown = true
            }
        }
        val status = if (requiredDown) "unavailable" else if (anyDown) "degraded" else "ready"
        return json(if (requiredDown) 503 else 200, Json.obj("status" to status, "upstreams" to upstreams))
    }

    private fun index() = json(200, Json.obj(
        "service" to "landed-quote-gateway",
        "description" to "Aggregates the LandedTT tariff matcher, rate engine, FX audit and freight quotes into one landed-cost quote.",
        "endpoints" to listOf(
            "GET /healthz", "GET /readyz", "GET /metrics",
            "POST /v1/landed-quote",
            "GET /v1/saved-quotes", "POST /v1/saved-quotes",
            "GET /v1/saved-quotes/{id}", "PATCH /v1/saved-quotes/{id}", "DELETE /v1/saved-quotes/{id}",
            "GET /v1/saved-quotes/{id}/history",
        ),
    ))

    private fun landedQuote(exchange: HttpExchange, requestId: String): Pair<Int, Pair<String, String>> {
        val bytes = exchange.requestBody.readNBytes(MAX_BODY + 1)
        if (bytes.size > MAX_BODY) return json(413, QuoteService.error(413, "request body too large", requestId).body)
        val text = String(bytes, Charsets.UTF_8)
        if (text.isBlank()) return json(400, QuoteService.error(400, "request body is required", requestId).body)
        val body = Json.parseObject(text) ?: return json(400, QuoteService.error(400, "invalid JSON body", requestId).body)
        val req = try {
            QuoteRequest.parse(body)
        } catch (e: QuoteRequest.Companion.Invalid) {
            return json(400, QuoteService.error(400, e.message ?: "invalid request", requestId).body)
        }
        val outcome = service.quote(req, requestId)
        if (outcome.status == 200) quotes.incrementAndGet()
        val category = outcome.body.getAsJsonObject("classification")?.strOrNull("category")
        log.info("{\"level\":\"info\",\"msg\":\"landed quote\",\"status\":${outcome.status},\"category\":\"${category ?: ""}\",\"request_id\":\"$requestId\"}")
        return json(outcome.status, outcome.body)
    }

    private fun metrics(): Pair<Int, Pair<String, String>> {
        val sb = StringBuilder()
        sb.append("# HELP landed_quote_gateway_requests_total HTTP requests handled.\n")
        sb.append("# TYPE landed_quote_gateway_requests_total counter\n")
        requests.toSortedMap().forEach { (key, count) ->
            val parts = key.split(' ')
            sb.append("landed_quote_gateway_requests_total{method=\"${parts[0]}\",route=\"${parts[1]}\",status=\"${parts[2]}\"} ${count.get()}\n")
        }
        sb.append("# HELP landed_quote_gateway_quotes_total Landed quotes returned successfully.\n")
        sb.append("# TYPE landed_quote_gateway_quotes_total counter\n")
        sb.append("landed_quote_gateway_quotes_total ${quotes.get()}\n")
        sb.append("# HELP landed_quote_gateway_errors_total Responses with a 4xx or 5xx status.\n")
        sb.append("# TYPE landed_quote_gateway_errors_total counter\n")
        sb.append("landed_quote_gateway_errors_total ${errors.get()}\n")
        sb.append("# HELP landed_quote_gateway_request_duration_milliseconds_sum Total request handling time.\n")
        sb.append("# TYPE landed_quote_gateway_request_duration_milliseconds_sum counter\n")
        sb.append("landed_quote_gateway_request_duration_milliseconds_sum ${durationSumMs.get()}\n")
        sb.append("# HELP landed_quote_gateway_uptime_seconds Seconds since start.\n")
        sb.append("# TYPE landed_quote_gateway_uptime_seconds gauge\n")
        sb.append("landed_quote_gateway_uptime_seconds ${java.time.Duration.between(started, Instant.now()).seconds}\n")
        sb.append("# HELP landed_quote_gateway_build_info Build information.\n")
        sb.append("# TYPE landed_quote_gateway_build_info gauge\n")
        sb.append("landed_quote_gateway_build_info{version=\"${cfg.version}\"} 1\n")
        return 200 to (sb.toString() to "text/plain; version=0.0.4; charset=utf-8")
    }

    private fun applyCors(exchange: HttpExchange) {
        val origin = exchange.requestHeaders.getFirst("Origin")
        val allowed = cfg.allowedOrigins
        val value = when {
            "*" in allowed -> "*"
            origin != null && allowed.any { it.equals(origin, ignoreCase = true) } -> origin
            else -> null
        }
        if ("*" !in allowed) exchange.responseHeaders.add("Vary", "Origin")
        if (value != null) {
            exchange.responseHeaders.set("Access-Control-Allow-Origin", value)
            exchange.responseHeaders.set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
            exchange.responseHeaders.set("Access-Control-Allow-Headers", "Content-Type, Accept, X-Request-Id, Authorization, Idempotency-Key")
            exchange.responseHeaders.set("Access-Control-Expose-Headers", "X-Request-Id, Location")
            exchange.responseHeaders.set("Access-Control-Max-Age", "600")
        }
    }

    private fun respond(exchange: HttpExchange, status: Int, body: String, contentType: String = "application/json; charset=utf-8", head: Boolean = false): Int {
        val bytes = body.toByteArray(Charsets.UTF_8)
        exchange.responseHeaders.set("Content-Type", contentType)
        exchange.responseHeaders.set("Cache-Control", "no-store")
        exchange.responseHeaders.set("X-Content-Type-Options", "nosniff")
        if (head) {
            exchange.sendResponseHeaders(status, -1)
        } else {
            exchange.sendResponseHeaders(status, bytes.size.toLong())
            exchange.responseBody.use { it.write(bytes) }
        }
        return status
    }

    private fun respond(exchange: HttpExchange, status: Int, body: JsonObject): Int = respond(exchange, status, Json.write(body))

    companion object {
        const val MAX_BODY = 64 * 1024
        private val ROUTES = setOf("/healthz", "/readyz", "/metrics", "/", "/v1/landed-quote")
    }
}
