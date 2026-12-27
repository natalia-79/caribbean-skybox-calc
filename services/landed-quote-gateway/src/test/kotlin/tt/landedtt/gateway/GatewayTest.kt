package tt.landedtt.gateway

import com.google.gson.JsonObject
import com.sun.net.httpserver.HttpServer
import tt.landedtt.gateway.Json.boolOrNull
import tt.landedtt.gateway.Json.numOrNull
import tt.landedtt.gateway.Json.objOrNull
import tt.landedtt.gateway.Json.strOrNull
import java.net.InetSocketAddress
import java.net.URI
import java.net.http.HttpClient
import java.net.http.HttpRequest
import java.net.http.HttpResponse
import java.time.Duration
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.CopyOnWriteArrayList
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertTrue
import org.junit.jupiter.api.DisplayName

/** Stub of one upstream service that records the requests it receives. */
class StubService(private val routes: MutableMap<String, Pair<Int, String>>) {
    private val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
    val bodies = ConcurrentHashMap<String, CopyOnWriteArrayList<JsonObject>>()

    val url: String get() = "http://127.0.0.1:${server.address.port}"

    init {
        server.createContext("/") { ex ->
            val path = ex.requestURI.path
            val text = String(ex.requestBody.readAllBytes(), Charsets.UTF_8)
            if (text.isNotBlank()) Json.parseObject(text)?.let { bodies.getOrPut(path) { CopyOnWriteArrayList() }.add(it) }
            val (status, body) = routes[path] ?: (404 to "{\"error\":\"not found\"}")
            val bytes = body.toByteArray()
            ex.responseHeaders.set("Content-Type", "application/json")
            ex.sendResponseHeaders(status, bytes.size.toLong())
            ex.responseBody.use { it.write(bytes) }
        }
        server.start()
    }

    fun reply(path: String, status: Int, body: String) {
        routes[path] = status to body
    }

    fun received(path: String): List<JsonObject> = bodies[path] ?: emptyList()

    fun stop() = server.stop(0)
}

class GatewayTest {
    private lateinit var tariff: StubService
    private lateinit var engine: StubService
    private lateinit var fx: StubService
    private lateinit var freight: StubService
    private lateinit var gateway: GatewayServer
    private val http = HttpClient.newHttpClient()

    private val dumbbells = """
        {"matched":true,"query":"dumbbells","best":{"item":"Dumbbells","category":"Exercise equipment (duty & tax waived)","custom":false,
        "duty_pct":0.0,"opt_pct":0.0,"vat_pct":0.0,"confidence":1.0,"score":100.0,"hs_hint":"9506.91","why":"waiver"},
        "matches":[{"item":"Dumbbells","category":"Exercise equipment (duty & tax waived)","custom":false,"confidence":1.0}]}
    """.trimIndent()

    private val stroller = """
        {"matched":true,"query":"stroller","best":{"item":"Stroller","category":"Home / kitchen goods","custom":true,
        "duty_pct":0.0,"opt_pct":7.0,"vat_pct":12.5,"confidence":1.0,"score":100.0},"matches":[]}
    """.trimIndent()

    private fun comparison() = """
        {"inputs":{},"duty_pct":0,"opt_pct":0,"vat_pct":0,"weight":{"actual_lb":8,"volumetric_lb":null,"basis":"actual"},
         "best":{"rank":1,"courier_id":"dexpress","official_name":"DExpress","billed_weight_lb":8,"courier_charges_usd":25.88,
                 "grand_total_usd":70.88,"grand_total_ttd":481.98,"incomplete":false,
                 "lines":[{"key":"freight","amount_usd":24.0},{"key":"fuel","amount_usd":1.88}],
                 "customs":{"cif_usd":70.88,"cif_ttd":481.98,"duty_ttd":0,"opt_ttd":0,"vat_ttd":0,"total_tax_ttd":0}},
         "ranked":[{"rank":1,"courier_id":"dexpress","official_name":"DExpress","grand_total_ttd":481.98,"lines":[]}],
         "unranked":[{"courier_id":"ezone","official_name":"eZone","exclusion_reason":"Rate unit unconfirmed"}]}
    """.trimIndent()

    private val audit = """
        {"assessment_fx_rate":6.7716,"tolerance_ttd":0.05,"lines":[{"status":"review","cif_usd":70.88,"cif_ttd":479.97,
         "total_tax_ttd":0.0,"landed_ttd":479.97,"courier_fx":{"fx_rate":6.8,"band":"commercial"},"findings":[]}]}
    """.trimIndent()

    private val forwarderQuotes = """
        {"cheapest_forwarder_id":"tradewind-ocean","cheapest_mode":"sea","rates_label":"example","disclaimer":"example",
         "quotes":[{"rank":1,"forwarder_id":"tradewind-ocean","forwarder_name":"Tradewind","mode":"sea","transit_days_min":21,
                    "transit_days_max":35,"comparison_total_usd":48.56,"comparison_total_ttd":330.21,
                    "landed_cost_handoff":{"freight_usd":40.56,"cif_usd":85.56}}]}
    """.trimIndent()

    @BeforeTest
    fun setUp() {
        tariff = StubService(mutableMapOf("/api/v1/tariff/classify" to (200 to dumbbells), "/healthz" to (200 to "{\"status\":\"ok\"}")))
        engine = StubService(mutableMapOf("/api/v1/compare" to (200 to comparison()), "/healthz" to (200 to "{\"status\":\"ok\"}")))
        fx = StubService(mutableMapOf("/api/v1/audit" to (200 to audit), "/healthz" to (200 to "{\"status\":\"ok\"}")))
        freight = StubService(mutableMapOf("/api/v1/freight/quotes" to (200 to forwarderQuotes), "/healthz" to (200 to "{\"status\":\"ok\"}")))
        gateway = GatewayServer(
            Config(
                port = 0,
                rateEngineUrl = engine.url,
                tariffMatcherUrl = tariff.url,
                fxAuditUrl = fx.url,
                freightQuotesUrl = freight.url,
                upstreamTimeout = Duration.ofSeconds(2),
            ),
        )
        gateway.start()
    }

    @AfterTest
    fun tearDown() {
        gateway.stop()
        listOf(tariff, engine, fx, freight).forEach { it.stop() }
    }

    private fun call(method: String, path: String, body: String? = null): Pair<Int, String> {
        val b = HttpRequest.newBuilder(URI.create("http://127.0.0.1:${gateway.port}$path")).timeout(Duration.ofSeconds(10))
        if (body != null) b.header("Content-Type", "application/json").method(method, HttpRequest.BodyPublishers.ofString(body))
        else b.method(method, HttpRequest.BodyPublishers.noBody())
        val res = http.send(b.build(), HttpResponse.BodyHandlers.ofString())
        return res.statusCode() to res.body()
    }

    private fun quote(body: String): Pair<Int, JsonObject> {
        val (status, text) = call("POST", "/v1/landed-quote", body)
        return status to (Json.parseObject(text) ?: error("non-JSON response: $text"))
    }

    @Test
    @DisplayName("health endpoint reports the service")
    fun health() {
        val (status, body) = call("GET", "/healthz")
        assertEquals(200, status)
        assertEquals("landed-quote-gateway", Json.parseObject(body)!!.strOrNull("service"))
    }

    @Test
    @DisplayName("readiness is ready when every upstream is up")
    fun readyAllUp() {
        val (status, body) = call("GET", "/readyz")
        assertEquals(200, status)
        assertEquals("ready", Json.parseObject(body)!!.strOrNull("status"))
    }

    @Test
    @DisplayName("readiness is degraded when an optional upstream is down and unavailable when the rate engine is down")
    fun readyDegraded() {
        fx.reply("/healthz", 500, "{}")
        val (degradedStatus, degraded) = call("GET", "/readyz")
        assertEquals(200, degradedStatus)
        assertEquals("degraded", Json.parseObject(degraded)!!.strOrNull("status"))

        engine.stop()
        val (downStatus, down) = call("GET", "/readyz")
        assertEquals(503, downStatus)
        assertEquals("unavailable", Json.parseObject(down)!!.strOrNull("status"))
    }

    @Test
    @DisplayName("classifies a description and aggregates courier, FX and forwarder results")
    fun aggregates() {
        val (status, body) = quote("""{"description":"dumbbells","item_value_usd":45,"weight_lb":8,"fx_rate":6.8,
            "dimensions":{"length_in":24,"width_in":18,"height_in":12}}""")
        assertEquals(200, status, body.toString())

        val classification = body.objOrNull("classification")!!
        assertEquals("Exercise equipment (duty & tax waived)", classification.strOrNull("category"))
        assertEquals("tariff-matcher", classification.strOrNull("category_source"))
        assertEquals("Dumbbells", classification.objOrNull("suggestion")!!.strOrNull("item"))

        val engineRequest = engine.received("/api/v1/compare").single()
        assertEquals("Exercise equipment (duty & tax waived)", engineRequest.strOrNull("category"))
        assertEquals(6.8, engineRequest.numOrNull("fx_rate"))
        assertEquals(24.0, engineRequest.objOrNull("dimensions")!!.numOrNull("length_in"))

        assertEquals("dexpress", body.objOrNull("couriers")!!.objOrNull("best")!!.strOrNull("courier_id"))
        assertEquals(1, body.objOrNull("couriers")!!.getAsJsonArray("unranked").size())

        val auditRequest = fx.received("/api/v1/audit").single().getAsJsonArray("shipments")[0].asJsonObject
        assertEquals("Exercise equipment (duty & tax waived)", auditRequest.strOrNull("category"))
        // Base freight plus fuel enters CIF.
        assertEquals(25.88, auditRequest.numOrNull("freight_usd"))
        assertEquals("review", body.objOrNull("fx_audit")!!.strOrNull("status"))
        assertEquals("commercial", body.objOrNull("fx_audit")!!.objOrNull("courier_fx")!!.strOrNull("band"))

        val freightRequest = freight.received("/api/v1/freight/quotes").single()
        val parcel = freightRequest.getAsJsonArray("parcels")[0].asJsonObject
        assertEquals("lb", parcel.strOrNull("weight_unit"))
        assertEquals("in", parcel.strOrNull("dimension_unit"))
        assertEquals("tradewind-ocean", body.objOrNull("freight_forwarders")!!.strOrNull("cheapest_forwarder_id"))
        assertEquals(0, body.getAsJsonArray("warnings").size())
    }

    @Test
    @DisplayName("applies item-specific rates for custom matches")
    fun customRates() {
        tariff.reply("/api/v1/tariff/classify", 200, stroller)
        val (status, body) = quote("""{"description":"stroller","item_value_usd":120,"weight_lb":15}""")
        assertEquals(200, status, body.toString())
        val engineRequest = engine.received("/api/v1/compare").single()
        assertEquals("custom", engineRequest.strOrNull("category"))
        assertEquals(0.0, engineRequest.numOrNull("custom_duty_pct"))
        assertEquals(7.0, engineRequest.numOrNull("custom_opt_pct"))
        assertEquals(12.5, engineRequest.numOrNull("custom_vat_pct"))
        assertTrue(body.objOrNull("classification")!!.boolOrNull("item_specific_rates_applied")!!)
        assertEquals("Home / kitchen goods", body.objOrNull("classification")!!.strOrNull("category"))
        assertEquals("skipped", body.objOrNull("fx_audit")!!.strOrNull("status"))
        assertTrue(fx.received("/api/v1/audit").isEmpty())
    }

    @Test
    @DisplayName("an explicit category wins over the matcher suggestion and is flagged when they differ")
    fun explicitCategory() {
        val (status, body) = quote("""{"description":"dumbbells","category":"Toys","item_value_usd":20,"weight_lb":2}""")
        assertEquals(200, status, body.toString())
        assertEquals("Toys", engine.received("/api/v1/compare").single().strOrNull("category"))
        assertEquals("request", body.objOrNull("classification")!!.strOrNull("category_source"))
        assertTrue(body.getAsJsonArray("warnings").any { it.asString.contains("differs") })
    }

    @Test
    @DisplayName("a category without a description does not call the tariff matcher")
    fun categoryOnly() {
        val (status, _) = quote("""{"category":"Books","item_value_usd":10,"weight_lb":1}""")
        assertEquals(200, status)
        assertTrue(tariff.received("/api/v1/tariff/classify").isEmpty())
        assertEquals("Books", engine.received("/api/v1/compare").single().strOrNull("category"))
    }

    @Test
    @DisplayName("an unmatched description returns 422 unless a category is supplied")
    fun unmatched() {
        tariff.reply("/api/v1/tariff/classify", 200, """{"matched":false,"best":null,"matches":[],"query":"zzqx"}""")
        val (status, body) = quote("""{"description":"zzqx","item_value_usd":10,"weight_lb":1}""")
        assertEquals(422, status)
        assertFalse(body.objOrNull("classification")!!.boolOrNull("matched")!!)
        assertTrue(engine.received("/api/v1/compare").isEmpty())

        val (fallback, _) = quote("""{"description":"zzqx","category":"Toys","item_value_usd":10,"weight_lb":1}""")
        assertEquals(200, fallback)
    }

    @Test
    @DisplayName("invalid requests are rejected before any upstream call")
    fun validation() {
        val cases = mapOf(
            """{"item_value_usd":10,"weight_lb":1}""" to "description or category is required",
            """{"category":"Books","weight_lb":1}""" to "item_value_usd is required",
            """{"category":"Books","item_value_usd":10,"weight_lb":0}""" to "weight_lb must be greater than zero",
            """{"category":"Books","item_value_usd":-1,"weight_lb":1}""" to "item_value_usd must be zero or greater",
            """{"category":"Books","item_value_usd":"ten","weight_lb":1}""" to "item_value_usd must be a number",
            """{"category":"Books","item_value_usd":10,"weight_lb":1,"destination":"grenada"}""" to "destination must be trinidad or tobago",
            """{"category":"Books","item_value_usd":10,"weight_lb":1,"fx_rate":0}""" to "fx_rate must be between 0 and 100",
            """{"category":"Books","item_value_usd":10,"weight_lb":1,"dimensions":{"length_in":2}}""" to "dimensions.width_in is required",
            """{"category":"Books","item_value_usd":10,"weight_lb":1,"forwarder_mode":"rail"}""" to "forwarder_mode must be air, sea or all",
            """{"category":"Books","item_value_usd":10,"weight_lb":1,"pre_alerted":"yes"}""" to "pre_alerted must be a boolean",
        )
        for ((body, message) in cases) {
            val (status, res) = quote(body)
            assertEquals(400, status, body)
            assertEquals(message, res.strOrNull("error"), body)
        }
        val (badJson, res) = quote("{not json")
        assertEquals(400, badJson)
        assertEquals("invalid JSON body", res.strOrNull("error"))
        assertTrue(engine.received("/api/v1/compare").isEmpty())
    }

    @Test
    @DisplayName("rate engine client errors are passed through and outages return 502")
    fun engineErrors() {
        engine.reply("/api/v1/compare", 400, """{"error":"unknown category \"Nope\""}""")
        val (status, body) = quote("""{"category":"Nope","item_value_usd":10,"weight_lb":1}""")
        assertEquals(400, status)
        assertEquals("unknown category \"Nope\"", body.strOrNull("error"))

        engine.stop()
        val (down, downBody) = quote("""{"category":"Books","item_value_usd":10,"weight_lb":1}""")
        assertEquals(502, down)
        assertTrue(downBody.strOrNull("error")!!.startsWith("rate engine unavailable"))
    }

    @Test
    @DisplayName("tariff matcher outage returns 502 unless a category is supplied")
    fun matcherOutage() {
        tariff.stop()
        val (status, body) = quote("""{"description":"dumbbells","item_value_usd":10,"weight_lb":1}""")
        assertEquals(502, status)
        assertTrue(body.strOrNull("error")!!.contains("pass a category"))

        val (ok, _) = quote("""{"description":"dumbbells","category":"Toys","item_value_usd":10,"weight_lb":1}""")
        assertEquals(200, ok)
    }

    @Test
    @DisplayName("optional upstream outages degrade the quote with warnings")
    fun optionalOutages() {
        fx.stop()
        freight.reply("/api/v1/freight/quotes", 503, """{"error":"busy"}""")
        val (status, body) = quote("""{"description":"dumbbells","item_value_usd":45,"weight_lb":8}""")
        assertEquals(200, status, body.toString())
        assertEquals("unavailable", body.objOrNull("fx_audit")!!.strOrNull("status"))
        assertEquals("unavailable", body.objOrNull("freight_forwarders")!!.strOrNull("status"))
        val warnings = body.getAsJsonArray("warnings").map { it.asString }
        assertEquals(2, warnings.size)
        assertTrue(warnings.any { it.startsWith("FX audit unavailable") })
        assertTrue(warnings.any { it.startsWith("Freight quotes unavailable") })
    }

    @Test
    @DisplayName("forwarder quotes can be skipped")
    fun skipForwarders() {
        val (status, body) = quote("""{"category":"Books","item_value_usd":10,"weight_lb":1,"include_forwarders":false}""")
        assertEquals(200, status)
        assertEquals("skipped", body.objOrNull("freight_forwarders")!!.strOrNull("status"))
        assertTrue(freight.received("/api/v1/freight/quotes").isEmpty())
    }

    @Test
    @DisplayName("routing rejects unknown paths and wrong methods")
    fun routing() {
        assertEquals(404, call("GET", "/nope").first)
        val (status, body) = call("GET", "/v1/landed-quote")
        assertEquals(405, status)
        assertEquals("method not allowed", Json.parseObject(body)!!.strOrNull("error"))
    }

    @Test
    @DisplayName("metrics count quotes")
    fun metrics() {
        quote("""{"category":"Books","item_value_usd":10,"weight_lb":1}""")
        val (status, body) = call("GET", "/metrics")
        assertEquals(200, status)
        assertTrue(body.contains("landed_quote_gateway_quotes_total 1"), body)
        assertNotNull(body.lines().firstOrNull { it.startsWith("landed_quote_gateway_requests_total") })
    }
}
