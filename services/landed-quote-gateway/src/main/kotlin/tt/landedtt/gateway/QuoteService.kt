package tt.landedtt.gateway

import com.google.gson.JsonArray
import com.google.gson.JsonObject
import tt.landedtt.gateway.Json.arrOrNull
import tt.landedtt.gateway.Json.boolOrNull
import tt.landedtt.gateway.Json.copyKeys
import tt.landedtt.gateway.Json.numOrNull
import tt.landedtt.gateway.Json.objOrNull
import tt.landedtt.gateway.Json.strOrNull
import java.util.concurrent.CompletableFuture
import java.util.concurrent.ExecutorService

/** Result of building a landed quote: an HTTP status and the JSON body to return. */
data class QuoteOutcome(val status: Int, val body: JsonObject)

/**
 * Builds one landed-cost quote from the LandedTT services:
 *
 * 1. tariff matcher (Rust) classifies the item description, unless the caller supplies a category;
 * 2. rate engine (Go) ranks skybox couriers by full landed cost for that category;
 * 3. FX audit (Python) reassesses the customs charges at the Central Bank rate and checks the exchange rate used;
 * 4. freight quotes (C#) compares forwarder air and sea options for the same parcel.
 *
 * The rate engine result is required. The FX audit and freight quotes are supplementary: if either is
 * unavailable the quote is still returned with that section marked unavailable and a warning.
 */
class QuoteService(
    private val cfg: Config,
    private val client: UpstreamClient,
    private val executor: ExecutorService,
) {
    private data class Classification(
        val category: String?,
        val source: String,
        val customRates: Boolean,
        val match: JsonObject?,
        val alternatives: JsonArray?,
        val matched: Boolean,
        val failure: QuoteOutcome? = null,
    )

    fun quote(req: QuoteRequest, requestId: String): QuoteOutcome {
        val warnings = mutableListOf<String>()
        val classification = classify(req, requestId)
        classification.failure?.let { return it }

        val category = classification.category
            ?: return error(422, "could not determine a customs category", requestId)

        // Items with their own published rate (for example strollers at 0% duty) are priced with
        // explicit percentages so the category default does not override the item rate.
        val useCustomRates = classification.customRates && req.category == null
        val engineBody = Json.obj(
            "item_value_usd" to req.itemValueUsd,
            "weight_lb" to req.weightLb,
            "category" to if (useCustomRates) "custom" else category,
            "destination" to req.destination,
            "pre_alerted" to req.preAlerted,
            "fx_rate" to req.fxRate,
        )
        req.customRates?.let {
            engineBody.addProperty("custom_duty_pct", it.dutyPct)
            engineBody.addProperty("custom_opt_pct", it.optPct)
            engineBody.addProperty("custom_vat_pct", it.vatPct)
        }
        if (useCustomRates && classification.match != null) {
            engineBody.addProperty("custom_duty_pct", classification.match.numOrNull("duty_pct") ?: 0.0)
            engineBody.addProperty("custom_opt_pct", classification.match.numOrNull("opt_pct") ?: 0.0)
            engineBody.addProperty("custom_vat_pct", classification.match.numOrNull("vat_pct") ?: 0.0)
        }
        req.dimensions?.let {
            engineBody.add("dimensions", Json.obj("length_in" to it.lengthIn, "width_in" to it.widthIn, "height_in" to it.heightIn))
        }

        val engine = client.post("rate-engine", cfg.rateEngineUrl, "/api/v1/compare", engineBody, requestId)
        if (!engine.ok) {
            if (engine.status in 400..499) {
                return error(engine.status, engine.body?.strOrNull("error") ?: "rate engine rejected the request", requestId)
            }
            return error(502, "rate engine unavailable (${engine.reason()})", requestId)
        }
        val comparison = engine.body!!

        val best = comparison.objOrNull("best")
        val bestFreight = best?.let { freightForCif(it) }

        val fxFuture = CompletableFuture.supplyAsync({ fxAudit(req, category, useCustomRates || req.customRates != null, bestFreight, requestId) }, executor)
        val complianceFuture = if (req.includeCompliance)
            CompletableFuture.supplyAsync({ compliance(req, category, requestId) }, executor)
        else null
        val freightFuture = CompletableFuture.supplyAsync({ forwarders(req, requestId) }, executor)
        val fx = fxFuture.join()
        val forwarders = freightFuture.join()

        val compliance = complianceFuture?.join()

        warnings += fx.warnings
        warnings += forwarders.warnings
        compliance?.let { warnings += it.warnings }
        if (classification.source == "tariff-matcher" && classification.match != null) {
            val confidence = classification.match.numOrNull("confidence")
            if (confidence != null && confidence < 0.6) {
                warnings += "The category match has low confidence; check the alternatives or pass a category explicitly."
            }
        }
        if (req.category != null && classification.match != null && classification.match.strOrNull("category") != req.category) {
            warnings += "The supplied category differs from the tariff matcher suggestion '${classification.match.strOrNull("category")}'."
        }

        val out = Json.obj(
            "request_id" to requestId,
            "request" to req.toJson(),
            "classification" to classificationJson(req, classification, category, useCustomRates),
        )
        out.add("customs_rates", Json.obj(
            "duty_pct" to comparison.get("duty_pct"),
            "opt_pct" to comparison.get("opt_pct"),
            "vat_pct" to comparison.get("vat_pct"),
        ))
        out.add("couriers", couriersJson(comparison))
        if (req.includeBreakdown) {
            val full = JsonObject()
            full.copyKeys(comparison, "duty_pct", "opt_pct", "vat_pct", "ranked", "unranked")
            out.add("comparison", full)
        }
        out.add("fx_audit", fx.section)
        out.add("freight_forwarders", forwarders.section)
        compliance?.let { out.add("import_compliance", it.section) }
        out.add("warnings", Json.arr(warnings))
        val sources = Json.obj(
            "tariff_matcher" to "services/tariff-matcher (Rust)",
            "rate_engine" to "services/rate-engine (Go)",
            "fx_audit" to "services/fx-audit (Python)",
            "freight_quotes" to "services/freight-quotes (C# / .NET)",
        )
        if (compliance != null) sources.addProperty("import_compliance", "services/import-compliance (Go)")
        out.add("sources", sources)
        out.addProperty(
            "disclaimer",
            "Estimates only. Customs assesses the final charges, and forwarder figures use example rate cards.",
        )
        return QuoteOutcome(200, out)
    }

    private fun classify(req: QuoteRequest, requestId: String): Classification {
        if (req.description == null) {
            return Classification(req.category, "request", false, null, null, true)
        }
        val res = client.post(
            "tariff-matcher",
            cfg.tariffMatcherUrl,
            "/api/v1/tariff/classify",
            Json.obj("description" to req.description, "limit" to 3),
            requestId,
        )
        if (!res.ok) {
            if (req.category != null) {
                // The caller's category is enough to price the shipment.
                return Classification(req.category, "request", false, null, null, true)
            }
            if (res.status in 400..499) {
                return Classification(null, "tariff-matcher", false, null, null, false,
                    error(res.status, res.body?.strOrNull("error") ?: "tariff matcher rejected the description", requestId))
            }
            return Classification(null, "tariff-matcher", false, null, null, false,
                error(502, "tariff matcher unavailable (${res.reason()}); pass a category to quote without it", requestId))
        }
        val body = res.body!!
        val matched = body.boolOrNull("matched") ?: false
        val best = body.objOrNull("best")
        val alternatives = body.arrOrNull("matches")
        if (req.category != null) {
            return Classification(req.category, "request", false, best, alternatives, matched)
        }
        if (!matched || best == null) {
            val out = error(422, "could not match '${req.description}' to a customs category; pass a category explicitly", requestId)
            out.body.add("classification", Json.obj("matched" to false, "description" to req.description, "alternatives" to (alternatives ?: JsonArray())))
            return Classification(null, "tariff-matcher", false, null, alternatives, false, out)
        }
        return Classification(best.strOrNull("category"), "tariff-matcher", best.boolOrNull("custom") ?: false, best, alternatives, true)
    }

    private fun classificationJson(req: QuoteRequest, c: Classification, category: String, useCustomRates: Boolean): JsonObject {
        val o = Json.obj(
            "category" to category,
            "category_source" to c.source,
            "description" to req.description,
            "matched" to c.matched,
            "item_specific_rates_applied" to useCustomRates,
        )
        c.match?.let { m ->
            val s = JsonObject()
            s.copyKeys(m, "item", "category", "confidence", "score", "custom", "duty_pct", "opt_pct", "vat_pct", "hs_hint", "why")
            o.add("suggestion", s)
        }
        if (c.alternatives != null) o.add("alternatives", c.alternatives)
        return o
    }

    /** Freight that enters CIF for the best courier: base freight plus fuel, which is treated as shipping cost. */
    private fun freightForCif(quote: JsonObject): Double? {
        val lines = quote.arrOrNull("lines") ?: return null
        var total = 0.0
        var found = false
        for (el in lines) {
            val line = el.takeIf { it.isJsonObject }?.asJsonObject ?: continue
            val key = line.strOrNull("key")
            if (key == "freight" || key == "fuel") {
                val amount = line.numOrNull("amount_usd")
                if (amount != null) {
                    total += amount
                    found = true
                }
            }
        }
        return if (found) Math.round(total * 100.0) / 100.0 else null
    }

    private data class Section(val section: JsonObject, val warnings: List<String> = emptyList())

    private fun fxAudit(req: QuoteRequest, category: String, useCustomRates: Boolean, freightUsd: Double?, requestId: String): Section {
        if (useCustomRates) {
            return Section(Json.obj(
                "status" to "skipped",
                "reason" to "The FX audit prices shipments by category, and this item has its own published rate.",
            ))
        }
        val shipment = Json.obj(
            "shipment_ref" to "landed-quote",
            "description" to req.description,
            "category" to category,
            "item_value_usd" to req.itemValueUsd,
            "freight_usd" to freightUsd,
            "weight_lb" to req.weightLb,
            "destination" to req.destination,
            "fx_rate" to req.fxRate,
        )
        req.dimensions?.let {
            shipment.addProperty("length_in", it.lengthIn)
            shipment.addProperty("width_in", it.widthIn)
            shipment.addProperty("height_in", it.heightIn)
        }
        val res = client.post("fx-audit", cfg.fxAuditUrl, "/api/v1/audit", Json.obj("shipments" to listOf(shipment)), requestId)
        if (!res.ok) {
            return Section(
                Json.obj("status" to "unavailable", "reason" to res.reason()),
                listOf("FX audit unavailable (${res.reason()}); the exchange-rate check was skipped."),
            )
        }
        val body = res.body!!
        val line = body.arrOrNull("lines")?.firstOrNull()?.takeIf { it.isJsonObject }?.asJsonObject
            ?: return Section(Json.obj("status" to "unavailable", "reason" to "FX audit returned no lines"),
                listOf("FX audit returned no result; the exchange-rate check was skipped."))
        val section = Json.obj("status" to (line.strOrNull("status") ?: "ok"))
        section.copyKeys(body, "assessment_fx_rate", "tolerance_ttd")
        section.copyKeys(line, "cif_usd", "cif_ttd", "duty_ttd", "opt_ttd", "vat_ttd", "total_tax_ttd", "landed_ttd",
            "courier_fx", "courier_fx_taxes", "weights", "findings")
        return Section(section)
    }

    private fun forwarders(req: QuoteRequest, requestId: String): Section {
        if (!req.includeForwarders) {
            return Section(Json.obj("status" to "skipped", "reason" to "include_forwarders is false"))
        }
        val parcel = Json.obj(
            "ref" to "P1",
            "weight" to req.weightLb,
            "weight_unit" to "lb",
            "declared_value_usd" to req.itemValueUsd,
        )
        req.dimensions?.let {
            parcel.addProperty("length", it.lengthIn)
            parcel.addProperty("width", it.widthIn)
            parcel.addProperty("height", it.heightIn)
            parcel.addProperty("dimension_unit", "in")
        }
        val body = Json.obj(
            "destination" to req.destination,
            "mode" to req.forwarderMode,
            "fx_rate" to req.fxRate,
            "parcels" to listOf(parcel),
        )
        val res = client.post("freight-quotes", cfg.freightQuotesUrl, "/api/v1/freight/quotes", body, requestId)
        if (!res.ok) {
            return Section(
                Json.obj("status" to "unavailable", "reason" to res.reason()),
                listOf("Freight quotes unavailable (${res.reason()}); forwarder options were skipped."),
            )
        }
        val r = res.body!!
        val quotes = JsonArray()
        r.arrOrNull("quotes")?.forEach { el ->
            val q = el.takeIf { it.isJsonObject }?.asJsonObject ?: return@forEach
            val s = JsonObject()
            s.copyKeys(q, "rank", "forwarder_id", "forwarder_name", "mode", "transit_days_min", "transit_days_max",
                "comparison_total_usd", "comparison_total_ttd")
            q.objOrNull("landed_cost_handoff")?.let { h ->
                val handoff = JsonObject()
                handoff.copyKeys(h, "freight_usd", "insurance_usd", "cif_usd", "cif_ttd", "fees_outside_cif_usd")
                s.add("landed_cost_handoff", handoff)
            }
            quotes.add(s)
        }
        val section = Json.obj("status" to "ok")
        section.copyKeys(r, "cheapest_forwarder_id", "cheapest_mode", "rates_label", "disclaimer")
        section.addProperty("dimensions_supplied", req.dimensions != null)
        section.add("quotes", quotes)
        return Section(section)
    }

    private fun compliance(req: QuoteRequest, category: String, requestId: String): Section {
        val baseUrl = cfg.importComplianceUrl
            ?: return Section(Json.obj("status" to "unavailable", "reason" to "import compliance screening is disabled"))
        val descriptions = listOfNotNull(req.description, req.complianceDescription).distinct()
        if (descriptions.any { it.toByteArray(Charsets.UTF_8).size > 300 }) {
            return Section(
                Json.obj("status" to "unavailable", "reason" to "description is too long for import screening"),
                listOf("Import screening was skipped because the description is too long."),
            )
        }
        val items = JsonArray()
        for (description in descriptions.ifEmpty { listOf<String?>(null) }) {
            val item = JsonObject()
            description?.let { item.addProperty("description", it) }
            item.addProperty("category", category)
            items.add(item)
        }
        val res = client.post(
            "import-compliance", baseUrl, "/api/v1/compliance/check",
            Json.obj("reference" to "landed-quote", "items" to items), requestId,
        )
        if (!res.ok) {
            return Section(
                Json.obj("status" to "unavailable", "reason" to res.reason()),
                listOf("Import compliance unavailable (${res.reason()}); import screening was skipped."),
            )
        }
        val body = res.body!!
        val outcome = body.strOrNull("outcome")
        if (outcome !in setOf("clear", "review", "restricted", "prohibited") || body.arrOrNull("items") == null) {
            return Section(
                Json.obj("status" to "unavailable", "reason" to "import compliance returned an invalid response"),
                listOf("Import compliance returned an invalid response; import screening was skipped."),
            )
        }
        val flags = JsonArray()
        body.arrOrNull("items")!!.forEach { el ->
            val rules = el.takeIf { it.isJsonObject }?.asJsonObject?.arrOrNull("matched_rules")
            rules?.forEach { rule ->
                rule.takeIf { it.isJsonObject }?.asJsonObject?.let { r ->
                    val flag = JsonObject()
                    flag.copyKeys(r, "id", "title", "outcome", "agencies", "permits", "summary")
                    flags.add(flag)
                }
            }
        }
        val section = Json.obj("status" to "ok", "outcome" to outcome)
        section.add("flags", flags)
        section.copyKeys(body, "required_permits", "ruleset", "warnings")
        return Section(section)
    }

    private fun couriersJson(comparison: JsonObject): JsonObject {
        fun summarize(el: com.google.gson.JsonElement): JsonObject? {
            val q = el.takeIf { it.isJsonObject }?.asJsonObject ?: return null
            val s = JsonObject()
            s.copyKeys(q, "rank", "courier_id", "official_name", "billed_weight_lb", "courier_charges_usd",
                "courier_charges_ttd", "grand_total_usd", "grand_total_ttd", "incomplete", "incomplete_reasons",
                "exclusion_reason", "badges")
            q.objOrNull("customs")?.let { c ->
                val customs = JsonObject()
                customs.copyKeys(c, "cif_usd", "cif_ttd", "duty_ttd", "opt_ttd", "vat_ttd", "total_tax_ttd")
                s.add("customs", customs)
            }
            return s
        }
        val ranked = JsonArray()
        comparison.arrOrNull("ranked")?.forEach { summarize(it)?.let(ranked::add) }
        val unranked = JsonArray()
        comparison.arrOrNull("unranked")?.forEach { summarize(it)?.let(unranked::add) }
        val out = JsonObject()
        out.copyKeys(comparison, "weight")
        comparison.objOrNull("best")?.let { summarize(it)?.let { b -> out.add("best", b) } }
        out.add("ranked", ranked)
        out.add("unranked", unranked)
        return out
    }

    companion object {
        fun error(status: Int, message: String, requestId: String? = null): QuoteOutcome {
            val o = Json.obj("error" to message)
            if (requestId != null) o.addProperty("request_id", requestId)
            return QuoteOutcome(status, o)
        }
    }
}
