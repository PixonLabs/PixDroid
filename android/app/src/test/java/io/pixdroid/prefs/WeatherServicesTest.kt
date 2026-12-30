package io.pixdroid.prefs

import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Test

class WeatherServicesTest {
    @Test
    fun readsAndWritesTheKeys() {
        val read = serviceKeys(Json.parseToJsonElement("""{"tools":{"weather":{"foreca":{"enabled":false,"api_key":"k"}}}}""").jsonObject)
        assertEquals(ServiceKey(false, "k"), read["foreca"])
        assertEquals(ServiceKey(), read["weather_channel"])
        assertEquals(read, serviceKeys(weatherPatch(read)))
    }
}
