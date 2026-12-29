package tt.landedtt.gateway

import com.google.gson.JsonObject
import tt.landedtt.gateway.Json.arrOrNull
import tt.landedtt.gateway.Json.numOrNull
import tt.landedtt.gateway.Json.objOrNull
import tt.landedtt.gateway.Json.strOrNull
import java.net.URI
import java.net.http.HttpClient
import java.net.http.HttpRequest
import java.net.http.HttpResponse
import java.time.Duration
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class BrowserGatewayTest {
    private lateinit var upstream: StubService
    private lateinit var gateway: GatewayServer
    private val http = HttpClient.newHttpClient()
    private val pages = "https://natalia-79.github.io"

    private val comparison = """
        {"duty_pct":5,"opt_pct":7,"vat_pct":12.5,
         "ranked":[{"courier_id":"dexpress","official_name":"DExpress","calculable":true,"ranked":true,"rank":1,
           "lines":[{"key":"freight","label":"Base air freight","amount_usd":10,"amount_ttd":67.72,"status":"calculated"}],
           "customs":{"cif_usd":90,"duty_pct":5,"opt_pct":7,"vat_pct":12.5},"notes":["note"],"badges":[]}],
         "unranked":[]}
    """.trimIndent()

    private val restricted = """
        {"outcome":"restricted","ruleset":{"id":"tt-sample","version":"1","status":"sample","disclaimer":"Sample rules only."},
         "items":[{"index":0,"outcome":"restricted","matched_rules":[{"id":"plants","title":"Plants and seeds",
           "outcome":"restricted","agencies":["Ministry of Agriculture"],"permits":["Plant import permit"],"summary":"A permit may be required."}]}],
         "required_permits":[{"permit":"Plant import permit"}],"warnings":[]}
    """.trimIndent()

    private fun config() = Config(
        port = 0,
        rateEngineUrl = upstream.url,
        tariffMatcherUrl = upstream.url,
        fxAuditUrl = upstream.url,
        freightQuotesUrl = upstream.url,
        importComplianceUrl = upstream.url,
        upstreamTimeout = Duration.ofSeconds(2),
        allowedOrigins = listOf(pages),
    )

    private fun start(cfg: Config = config()) {
        gateway = GatewayServer(cfg)
        gateway.start()
    }

    @BeforeTest
    fun setUp() {
        upstream = StubService(
            mutableMapOf(
                "/api/v1/compare" to (200 to comparison),
                "/api/v1/audit" to (200 to """{"lines":[{"status":"ok"}]}"""),
                "/api/v1/compliance/check" to (200 to restricted),
            ),
        )
        start()
    }

    @AfterTest
    fun tearDown() {
        gateway.stop()
        upstream.stop()
    }

    private fun request(method: String, body: String? = null, origin: String? = pages): HttpResponse<String> {
        val b = HttpRequest.newBuilder(URI.create("http://127.0.0.1:" + gateway.port + "/v1/landed-quote"))
            .timeout(Duration.ofSeconds(10))
        origin?.let { b.header("Origin", it) }
        if (body != null) {
            b.header("Content-Type", "application/json").method(method, HttpRequest.BodyPublishers.ofString(body))
        } else {
            b.header("Access-Control-Request-Method", "POST")
                .header("Access-Control-Request-Headers", "content-type,accept")
                .method(method, HttpRequest.BodyPublishers.noBody())
        }
        return http.send(b.build(), HttpResponse.BodyHandlers.ofString())
    }

    private fun body(extra: String, category: String): String {
        val o = Json.parseObject("""{"item_value_usd":80,"weight_lb":2,"include_forwarders":false}""")!!
        o.addProperty("category", category)
        if (extra.isNotEmpty()) Json.parseObject("{" + extra + "}")!!.entrySet().forEach { o.add(it.key, it.value) }
        return Json.write(o)
    }

    private fun quote(extra: String = "", category: String = "Home / kitchen goods"): Pair<Int, JsonObject> {
        val res = request("POST", body(extra, category))
        return res.statusCode() to Json.parseObject(res.body())!!
    }

    @Test
    fun detailedQuoteIncludesFullBreakdownAndComplianceFlags() {
        val (status, body) = quote( """  "include_breakdown":true,"include_compliance":true,"compliance_description":"tomato seeds"  """ )
        assertEquals(200, status, body.toString())
        val courier = body.objOrNull("comparison")!!.arrOrNull("ranked")!![0].asJsonObject
        assertEquals("Base air freight", courier.arrOrNull("lines")!![0].asJsonObject.strOrNull("label"))
        assertEquals(5.0, courier.objOrNull("customs")!!.numOrNull("duty_pct"))
        assertEquals(1, courier.arrOrNull("notes")!!.size())

        val screening = body.objOrNull("import_compliance")!!
        assertEquals("ok", screening.strOrNull("status"))
        assertEquals("restricted", screening.strOrNull("outcome"))
        val flag = screening.arrOrNull("flags")!![0].asJsonObject
        assertEquals("plants", flag.strOrNull("id"))
        assertEquals("Plant import permit", flag.arrOrNull("permits")!![0].asString)
        assertEquals("Sample rules only.", screening.objOrNull("ruleset")!!.strOrNull("disclaimer"))

        val sent = upstream.received("/api/v1/compliance/check").single().arrOrNull("items")!![0].asJsonObject
        assertEquals("tomato seeds", sent.strOrNull("description"))
        assertEquals("Home / kitchen goods", sent.strOrNull("category"))
        assertTrue(upstream.received("/api/v1/tariff/classify").isEmpty())
    }

    @Test
    fun existingRequestsKeepOriginalResponseShape() {
        val (status, body) = quote()
        assertEquals(200, status)
        assertFalse(body.has("comparison"))
        assertFalse(body.has("import_compliance"))
        assertTrue(upstream.received("/api/v1/compliance/check").isEmpty())
    }

    @Test
    fun customTaxPercentagesAreForwarded() {
        val (status, body) = quote(""" "custom_duty_pct":5,"custom_opt_pct":0,"custom_vat_pct":12.5 """, "custom")
        assertEquals(200, status, body.toString())
        val sent = upstream.received("/api/v1/compare").single()
        assertEquals("custom", sent.strOrNull("category"))
        assertEquals(5.0, sent.numOrNull("custom_duty_pct"))
        assertEquals(0.0, sent.numOrNull("custom_opt_pct"))
        assertEquals(12.5, sent.numOrNull("custom_vat_pct"))
        assertEquals("skipped", body.objOrNull("fx_audit")!!.strOrNull("status"))
    }

    @Test
    fun invalidCustomTaxPercentagesAreRejected() {
        val invalid = listOf(
            "custom" to """ "custom_duty_pct":5 """,
            "custom" to """ "custom_duty_pct":-1,"custom_opt_pct":7,"custom_vat_pct":12.5 """,
            "custom" to """ "custom_duty_pct":5,"custom_opt_pct":101,"custom_vat_pct":12.5 """,
            "custom" to """ "custom_duty_pct":"5","custom_opt_pct":7,"custom_vat_pct":12.5 """,
            "Books" to """ "custom_duty_pct":5,"custom_opt_pct":7,"custom_vat_pct":12.5 """,
            "Books" to """ "include_compliance":"yes" """,
        )
        for ((category, extra) in invalid) {
            assertEquals(400, quote(extra, category).first, extra)
        }
        assertTrue(upstream.received("/api/v1/compare").isEmpty())
    }

    @Test
    fun complianceOutageOrMalformedResponseKeepsPricedQuote() {
        upstream.reply("/api/v1/compliance/check", 503, """{"error":"busy"}""")
        val (status, body) = quote(""" "include_breakdown":true,"include_compliance":true """)
        assertEquals(200, status)
        assertTrue(body.has("comparison"))
        assertEquals("unavailable", body.objOrNull("import_compliance")!!.strOrNull("status"))
        assertTrue(body.getAsJsonArray("warnings").any { it.asString.startsWith("Import compliance unavailable") })

        upstream.reply("/api/v1/compliance/check", 200, """{"outcome":"unknown"}""")
        val (second, malformed) = quote(""" "include_compliance":true """)
        assertEquals(200, second)
        assertEquals("unavailable", malformed.objOrNull("import_compliance")!!.strOrNull("status"))
    }

    @Test
    fun complianceScreeningCanBeDisabled() {
        gateway.stop()
        start(config().copy(importComplianceUrl = null))
        val (status, body) = quote(""" "include_compliance":true """)
        assertEquals(200, status)
        assertEquals("unavailable", body.objOrNull("import_compliance")!!.strOrNull("status"))
        assertTrue(upstream.received("/api/v1/compliance/check").isEmpty())
        assertNull(Config.fromEnv(mapOf("IMPORT_COMPLIANCE_URL" to "off")).importComplianceUrl)
        assertEquals("http://compliance:8086", Config.fromEnv(mapOf("IMPORT_COMPLIANCE_URL" to "http://compliance:8086/")).importComplianceUrl)
    }

    @Test
    fun preflightAllowsConfiguredBrowserOriginsAndRestrictsOthers() {
        val allowed = request("OPTIONS")
        assertEquals(204, allowed.statusCode())
        assertEquals(pages, allowed.headers().firstValue("Access-Control-Allow-Origin").orElse(null))
        assertTrue(allowed.headers().firstValue("Access-Control-Allow-Headers").orElse("").contains("Accept"))
        assertTrue(allowed.headers().firstValue("Access-Control-Allow-Headers").orElse("").contains("Content-Type"))
        assertEquals("600", allowed.headers().firstValue("Access-Control-Max-Age").orElse(null))
        assertEquals("Origin", allowed.headers().firstValue("Vary").orElse(null))

        val denied = request("OPTIONS", origin = "https://other.example")
        assertNull(denied.headers().firstValue("Access-Control-Allow-Origin").orElse(null))
        assertEquals("Origin", denied.headers().firstValue("Vary").orElse(null))

        val post = request("POST", body("", "Books"))
        assertEquals(200, post.statusCode())
        assertEquals(pages, post.headers().firstValue("Access-Control-Allow-Origin").orElse(null))
    }

    @Test
    fun originConfigurationNormalizesTrailingSlashes() {
        val cfg = Config.fromEnv(mapOf("CORS_ALLOWED_ORIGINS" to (" " + pages + "/ , http://localhost:5173 ")))
        assertEquals(listOf(pages, "http://localhost:5173"), cfg.allowedOrigins)
        gateway.stop()
        start(config().copy(allowedOrigins = cfg.allowedOrigins))
        assertEquals(pages, request("OPTIONS").headers().firstValue("Access-Control-Allow-Origin").orElse(null))
    }
}
