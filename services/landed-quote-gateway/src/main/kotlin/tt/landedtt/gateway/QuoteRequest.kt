package tt.landedtt.gateway

import com.google.gson.JsonElement
import com.google.gson.JsonObject
import com.google.gson.JsonPrimitive
import tt.landedtt.gateway.Json.boolOrNull
import tt.landedtt.gateway.Json.numOrNull
import tt.landedtt.gateway.Json.objOrNull
import tt.landedtt.gateway.Json.strOrNull

data class CustomRates(val dutyPct: Double, val optPct: Double, val vatPct: Double)

data class Dimensions(val lengthIn: Double, val widthIn: Double, val heightIn: Double)

/** Validated input for POST /v1/landed-quote. */
data class QuoteRequest(
    val description: String?,
    val category: String?,
    val itemValueUsd: Double,
    val weightLb: Double,
    val destination: String,
    val preAlerted: Boolean,
    val fxRate: Double?,
    val dimensions: Dimensions?,
    val includeForwarders: Boolean,
    val forwarderMode: String,
    val customRates: CustomRates? = null,
    val includeBreakdown: Boolean = false,
    val includeCompliance: Boolean = false,
    val complianceDescription: String? = null,
) {
    fun toJson(): JsonObject = normalized().apply {
        customRates?.let {
            addProperty("custom_duty_pct", it.dutyPct)
            addProperty("custom_opt_pct", it.optPct)
            addProperty("custom_vat_pct", it.vatPct)
        }
        if (includeBreakdown) addProperty("include_breakdown", true)
        if (includeCompliance) addProperty("include_compliance", true)
        complianceDescription?.let { addProperty("compliance_description", it) }
    }

    private fun normalized(): JsonObject = Json.obj(
        "description" to description,
        "category" to category,
        "item_value_usd" to itemValueUsd,
        "weight_lb" to weightLb,
        "destination" to destination,
        "pre_alerted" to preAlerted,
        "fx_rate" to fxRate,
        "dimensions" to dimensions?.let {
            Json.obj("length_in" to it.lengthIn, "width_in" to it.widthIn, "height_in" to it.heightIn)
        },
        "include_forwarders" to includeForwarders,
        "forwarder_mode" to forwarderMode,
    )

    companion object {
        class Invalid(message: String) : IllegalArgumentException(message)

        private fun invalid(msg: String): Nothing = throw Invalid(msg)

        private fun number(o: JsonObject, key: String): Double? {
            val el: JsonElement = o.get(key) ?: return null
            if (el.isJsonNull) return null
            if (el is JsonPrimitive && el.isNumber) return el.asDouble
            invalid("$key must be a number")
        }

        private fun string(o: JsonObject, key: String): String? {
            val el = o.get(key) ?: return null
            if (el.isJsonNull) return null
            if (el is JsonPrimitive && el.isString) return el.asString.trim().takeIf { it.isNotEmpty() }
            invalid("$key must be a string")
        }

        private fun boolean(o: JsonObject, key: String, default: Boolean): Boolean {
            val el = o.get(key) ?: return default
            if (el.isJsonNull) return default
            return o.boolOrNull(key) ?: invalid("$key must be a boolean")
        }

        fun parse(body: JsonObject): QuoteRequest {
            val description = string(body, "description")
            if (description != null && description.length > 200) invalid("description must be at most 200 characters")
            val category = string(body, "category")
            if (description == null && category == null) invalid("description or category is required")

            val value = number(body, "item_value_usd") ?: invalid("item_value_usd is required")
            if (value < 0) invalid("item_value_usd must be zero or greater")
            if (value > 1_000_000) invalid("item_value_usd exceeds the supported maximum of 1,000,000")

            val weight = number(body, "weight_lb") ?: invalid("weight_lb is required")
            if (weight <= 0) invalid("weight_lb must be greater than zero")
            if (weight > 1000) invalid("weight_lb exceeds the supported maximum of 1000")

            val destination = (string(body, "destination") ?: "trinidad").lowercase()
            if (destination != "trinidad" && destination != "tobago") invalid("destination must be trinidad or tobago")

            val fx = number(body, "fx_rate")
            if (fx != null && (fx <= 0 || fx > 100)) invalid("fx_rate must be between 0 and 100")

            val dims = body.get("dimensions")?.takeIf { !it.isJsonNull }?.let {
                val d = body.objOrNull("dimensions") ?: invalid("dimensions must be an object with length_in, width_in and height_in")
                val l = number(d, "length_in") ?: invalid("dimensions.length_in is required")
                val w = number(d, "width_in") ?: invalid("dimensions.width_in is required")
                val h = number(d, "height_in") ?: invalid("dimensions.height_in is required")
                for ((n, v) in listOf("length_in" to l, "width_in" to w, "height_in" to h)) {
                    if (v <= 0 || v > 200) invalid("dimensions.$n must be greater than 0 and at most 200")
                }
                Dimensions(l, w, h)
            }

            val mode = (string(body, "forwarder_mode") ?: "all").lowercase()
            if (mode !in setOf("air", "sea", "all")) invalid("forwarder_mode must be air, sea or all")

            val rateKeys = listOf("custom_duty_pct", "custom_opt_pct", "custom_vat_pct")
            val rates = rateKeys.map { number(body, it) }
            val customRates = if (rates.any { it != null }) {
                if (category != "custom") invalid("custom tax percentages require category to be custom")
                rateKeys.zip(rates).forEach { (key, rate) ->
                    if (rate == null || !rate.isFinite() || rate < 0 || rate > 100) {
                        invalid("$key must be a number between 0 and 100")
                    }
                }
                CustomRates(rates[0]!!, rates[1]!!, rates[2]!!)
            } else null

            val complianceDescription = string(body, "compliance_description")
            if (complianceDescription != null && complianceDescription.length > 200) {
                invalid("compliance_description must be at most 200 characters")
            }

            return QuoteRequest(
                customRates = customRates,
                includeBreakdown = boolean(body, "include_breakdown", false),
                includeCompliance = boolean(body, "include_compliance", false),
                complianceDescription = complianceDescription,
                description = description,
                category = category,
                itemValueUsd = value,
                weightLb = weight,
                destination = destination,
                preAlerted = boolean(body, "pre_alerted", true),
                fxRate = fx,
                dimensions = dims,
                includeForwarders = boolean(body, "include_forwarders", true),
                forwarderMode = mode,
            )
        }
    }
}
