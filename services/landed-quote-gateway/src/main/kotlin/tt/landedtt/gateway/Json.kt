package tt.landedtt.gateway

import com.google.gson.GsonBuilder
import com.google.gson.JsonArray
import com.google.gson.JsonElement
import com.google.gson.JsonNull
import com.google.gson.JsonObject
import com.google.gson.JsonParser
import com.google.gson.JsonPrimitive

/** Small helpers over Gson's tree model so upstream payloads can be passed through unchanged. */
object Json {
    private val gson = GsonBuilder().serializeNulls().disableHtmlEscaping().create()
    private val pretty = GsonBuilder().serializeNulls().disableHtmlEscaping().setPrettyPrinting().create()

    fun parse(text: String): JsonElement = JsonParser.parseString(text)

    fun parseObject(text: String): JsonObject? =
        try {
            val el = JsonParser.parseString(text)
            if (el.isJsonObject) el.asJsonObject else null
        } catch (_: RuntimeException) {
            null
        }

    fun write(element: JsonElement, indent: Boolean = false): String =
        (if (indent) pretty else gson).toJson(element)

    fun obj(vararg pairs: Pair<String, Any?>): JsonObject {
        val o = JsonObject()
        for ((k, v) in pairs) o.add(k, toElement(v))
        return o
    }

    fun arr(items: Iterable<Any?>): JsonArray {
        val a = JsonArray()
        for (i in items) a.add(toElement(i))
        return a
    }

    fun toElement(v: Any?): JsonElement =
        when (v) {
            null -> JsonNull.INSTANCE
            is JsonElement -> v
            is String -> JsonPrimitive(v)
            is Number -> JsonPrimitive(v)
            is Boolean -> JsonPrimitive(v)
            is Iterable<*> -> arr(v)
            else -> throw IllegalArgumentException("unsupported JSON value: ${v::class}")
        }

    fun JsonObject.objOrNull(key: String): JsonObject? =
        get(key)?.takeIf { it.isJsonObject }?.asJsonObject

    fun JsonObject.arrOrNull(key: String): JsonArray? =
        get(key)?.takeIf { it.isJsonArray }?.asJsonArray

    fun JsonObject.strOrNull(key: String): String? =
        get(key)?.takeIf { it.isJsonPrimitive && it.asJsonPrimitive.isString }?.asString

    fun JsonObject.numOrNull(key: String): Double? =
        get(key)?.takeIf { it.isJsonPrimitive && it.asJsonPrimitive.isNumber }?.asDouble

    fun JsonObject.boolOrNull(key: String): Boolean? =
        get(key)?.takeIf { it.isJsonPrimitive && it.asJsonPrimitive.isBoolean }?.asBoolean

    fun JsonObject.copyKeys(source: JsonObject?, vararg keys: String) {
        if (source == null) return
        for (k in keys) if (source.has(k)) add(k, source.get(k))
    }
}
