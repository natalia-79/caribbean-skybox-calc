using System.Net;
using System.Net.Http.Json;
using System.Text;
using System.Text.Json;
using FreightQuotes;
using Microsoft.AspNetCore.Mvc.Testing;
using Xunit;

namespace FreightQuotes.Tests;

public static class TestCatalog
{
    public static RateCatalog Load() => RateCatalog.Load(Path.Combine(AppContext.BaseDirectory, "config", "forwarders.json"));

    public static QuoteEngine Engine() => new(Load());

    public static QuoteRequest Request(params ParcelInput[] parcels) => new() { Parcels = parcels.ToList() };

    public static ParcelInput Box(decimal l, decimal w, decimal h, decimal weight, string dimUnit = "cm", string weightUnit = "kg", decimal value = 0, string? reference = null) =>
        new() { Ref = reference, Length = l, Width = w, Height = h, DimensionUnit = dimUnit, Weight = weight, WeightUnit = weightUnit, DeclaredValueUsd = value };

    public static ForwarderQuote Find(QuoteResponse r, string forwarder, string mode) =>
        r.Quotes.Single(q => q.ForwarderId == forwarder && q.Mode == mode);
}

public class VolumetricWeightTests
{
    [Fact]
    public void Metric_divisor_6000_gives_volume_over_6000()
    {
        var card = new RateCard { BillingUnit = "kg", DimDivisor = 6000 };
        var parcel = new NormalizedParcel("A", 50, 40, 30, 4, 8.818m, 0, true);
        Assert.Equal(10m, QuoteEngine.VolumetricWeight(parcel, card));
    }

    [Fact]
    public void Imperial_divisor_139_uses_cubic_inches()
    {
        var card = new RateCard { BillingUnit = "lb", DimDivisor = 139 };
        // 20 x 20 x 20 in = 8000 in3 / 139 = 57.554 lb
        var parcel = new NormalizedParcel("A", 50.8m, 50.8m, 50.8m, 1, 2.2m, 0, true);
        Assert.Equal(57.554m, Money.Round3(QuoteEngine.VolumetricWeight(parcel, card)));
    }

    [Fact]
    public void Parcels_without_dimensions_have_zero_volumetric_weight()
    {
        var card = new RateCard { BillingUnit = "lb", DimDivisor = 139 };
        var parcel = new NormalizedParcel("A", 0, 0, 0, 3, 6.6m, 0, false);
        Assert.Equal(0m, QuoteEngine.VolumetricWeight(parcel, card));
    }

    [Fact]
    public void Chargeable_weight_is_the_greater_of_actual_and_volumetric()
    {
        var r = TestCatalog.Engine().Quote(TestCatalog.Request(TestCatalog.Box(50, 40, 30, 4)));
        var bulky = TestCatalog.Find(r, "tradewind-ocean", "air").Separate[0];
        Assert.Equal(10m, bulky.VolumetricWeight);
        Assert.Equal(10m, bulky.ChargeableWeight);
        Assert.True(bulky.DimensionalWeightApplied);

        var dense = TestCatalog.Engine().Quote(TestCatalog.Request(TestCatalog.Box(20, 20, 20, 15)));
        var heavy = TestCatalog.Find(dense, "tradewind-ocean", "air").Separate[0];
        Assert.Equal(15m, heavy.ChargeableWeight);
        Assert.False(heavy.DimensionalWeightApplied);
    }

    [Fact]
    public void Inch_and_pound_inputs_match_centimetre_and_kilogram_inputs()
    {
        var metric = TestCatalog.Engine().Quote(TestCatalog.Request(TestCatalog.Box(50.8m, 50.8m, 50.8m, 4.5359237m)));
        var imperial = TestCatalog.Engine().Quote(TestCatalog.Request(TestCatalog.Box(20, 20, 20, 10, "in", "lb")));
        foreach (var q in metric.Quotes)
        {
            var other = TestCatalog.Find(imperial, q.ForwarderId, q.Mode);
            Assert.Equal(q.Separate[0].VolumetricWeight, other.Separate[0].VolumetricWeight);
            Assert.Equal(q.ComparisonTotalUsd, other.ComparisonTotalUsd);
        }
    }

    [Fact]
    public void Larger_divisor_yields_lower_volumetric_weight()
    {
        var r = TestCatalog.Engine().Quote(TestCatalog.Request(TestCatalog.Box(60, 50, 40, 3)));
        var d139 = TestCatalog.Find(r, "gulfstream-cargo", "air").Separate[0].VolumetricWeight;
        var d166 = TestCatalog.Find(r, "island-link-freight", "air").Separate[0].VolumetricWeight;
        Assert.True(d166 < d139);
    }
}

public class PricingTests
{
    [Fact]
    public void Whole_pound_rounding_rounds_billed_weight_up()
    {
        // 6 lb actual, small box: billed 6 lb. 6.2 lb rounds to 7 lb.
        var r = TestCatalog.Engine().Quote(TestCatalog.Request(TestCatalog.Box(10, 10, 10, 6.2m, "cm", "lb")));
        Assert.Equal(7m, TestCatalog.Find(r, "gulfstream-cargo", "air").Separate[0].BilledWeight);
    }

    [Fact]
    public void Half_unit_rounding_rounds_up_to_half_kilogram()
    {
        var r = TestCatalog.Engine().Quote(TestCatalog.Request(TestCatalog.Box(10, 10, 10, 3.2m)));
        Assert.Equal(3.5m, TestCatalog.Find(r, "caroni-consolidators", "air").Separate[0].BilledWeight);
        Assert.Equal(4m, TestCatalog.Find(r, "tradewind-ocean", "air").Separate[0].BilledWeight);
    }

    [Fact]
    public void Exact_increment_is_not_rounded_up_further()
    {
        Assert.Equal(3m, Money.CeilToStep(3m, 1m));
        Assert.Equal(3.5m, Money.CeilToStep(3.5m, 0.5m));
        Assert.Equal(4m, Money.CeilToStep(3.01m, 1m));
    }

    [Fact]
    public void Minimum_charge_applies_to_light_parcels()
    {
        var r = TestCatalog.Engine().Quote(TestCatalog.Request(TestCatalog.Box(10, 10, 10, 0.3m)));
        var q = TestCatalog.Find(r, "island-link-freight", "air").Separate[0];
        Assert.True(q.Charges.MinimumApplied);
        Assert.Equal(10.00m, q.Charges.BaseFreight);
        // fuel 12.5% of 10 = 1.25, handling 6.00
        Assert.Equal(1.25m, q.Charges.FuelSurcharge);
        Assert.Equal(17.25m, q.Charges.TotalUsd);
    }

    [Fact]
    public void Tier_rate_depends_on_billed_weight()
    {
        var light = TestCatalog.Engine().Quote(TestCatalog.Request(TestCatalog.Box(10, 10, 10, 2m, "cm", "lb")));
        var heavy = TestCatalog.Engine().Quote(TestCatalog.Request(TestCatalog.Box(10, 10, 10, 25m, "cm", "lb")));
        Assert.Equal(4.75m, TestCatalog.Find(light, "gulfstream-cargo", "air").Separate[0].RatePerUnit);
        Assert.Equal(3.65m, TestCatalog.Find(heavy, "gulfstream-cargo", "air").Separate[0].RatePerUnit);
    }

    [Fact]
    public void Breakdown_sums_to_total_and_converts_to_ttd()
    {
        var r = TestCatalog.Engine().Quote(new QuoteRequest
        {
            Insure = true,
            Parcels = new() { TestCatalog.Box(30, 30, 30, 8, value: 200) },
        });
        foreach (var q in r.Quotes)
        {
            var c = q.Separate[0].Charges;
            Assert.Equal(c.TotalUsd, c.BaseFreight + c.FuelSurcharge + c.HandlingFee + c.ConsolidationFee + c.Insurance);
            Assert.Equal(Money.Round2(c.TotalUsd * 6.7716m), c.TotalTtd);
            Assert.True(c.Insurance > 0);
        }
    }

    [Fact]
    public void Insurance_is_excluded_unless_requested_and_respects_minimum()
    {
        var parcel = TestCatalog.Box(30, 30, 30, 8, value: 20);
        var without = TestCatalog.Engine().Quote(TestCatalog.Request(parcel));
        Assert.All(without.Quotes, q => Assert.Equal(0m, q.Separate[0].Charges.Insurance));

        var with = TestCatalog.Engine().Quote(new QuoteRequest { Insure = true, Parcels = new() { parcel } });
        // 1.5% of 20 = 0.30, below the 2.00 minimum
        Assert.Equal(2.00m, TestCatalog.Find(with, "gulfstream-cargo", "air").Separate[0].Charges.Insurance);
    }

    [Fact]
    public void Custom_fx_rate_is_used_for_ttd()
    {
        var r = TestCatalog.Engine().Quote(new QuoteRequest { FxRate = 7m, Parcels = new() { TestCatalog.Box(30, 30, 30, 8) } });
        var q = r.Quotes[0];
        Assert.Equal(7m, r.FxRate);
        Assert.Equal(Money.Round2(q.ComparisonTotalUsd * 7m), q.ComparisonTotalTtd);
    }
}

public class ConsolidationAndRankingTests
{
    private static QuoteRequest TwoParcels() => TestCatalog.Request(
        TestCatalog.Box(50, 40, 30, 4, value: 120, reference: "A"),
        TestCatalog.Box(16, 12, 10, 6, "in", "lb", 60, "B"));

    [Fact]
    public void Consolidation_reports_savings_against_separate_shipments()
    {
        var r = TestCatalog.Engine().Quote(TwoParcels());
        foreach (var q in r.Quotes)
        {
            Assert.Equal(q.Separate.Sum(s => s.Charges.TotalUsd), q.Consolidation.SeparateTotalUsd);
            Assert.Equal(q.Consolidated.Charges.TotalUsd, q.Consolidation.ConsolidatedTotalUsd);
            Assert.Equal(q.Consolidation.SeparateTotalUsd - q.Consolidation.ConsolidatedTotalUsd, q.Consolidation.SavingsUsd);
            Assert.Equal(q.Consolidation.ConsolidatedTotalUsd, q.ComparisonTotalUsd);
        }
        Assert.Contains(r.Quotes, q => q.Consolidation.SavingsUsd > 0);
    }

    [Fact]
    public void Consolidated_volumetric_weight_sums_parcel_volumes()
    {
        var r = TestCatalog.Engine().Quote(TwoParcels());
        var q = TestCatalog.Find(r, "tradewind-ocean", "sea");
        Assert.Equal(Money.Round3(q.Separate.Sum(s => s.VolumetricWeight)), q.Consolidated.VolumetricWeight);
        Assert.Equal(6.00m, q.Consolidated.Charges.ConsolidationFee);
    }

    [Fact]
    public void Single_parcel_has_no_consolidation_fee_and_zero_savings()
    {
        var r = TestCatalog.Engine().Quote(TestCatalog.Request(TestCatalog.Box(30, 30, 30, 8)));
        Assert.All(r.Quotes, q =>
        {
            Assert.Equal(0m, q.Consolidated.Charges.ConsolidationFee);
            Assert.Equal(0m, q.Consolidation.SavingsUsd);
            Assert.Equal("single", q.LandedCostHandoff.ShipmentOption);
        });
    }

    [Fact]
    public void Quotes_are_ranked_cheapest_first()
    {
        var r = TestCatalog.Engine().Quote(TwoParcels());
        Assert.Equal(7, r.Quotes.Count);
        for (var i = 1; i < r.Quotes.Count; i++)
        {
            Assert.True(r.Quotes[i - 1].ComparisonTotalUsd <= r.Quotes[i].ComparisonTotalUsd);
            Assert.Equal(i + 1, r.Quotes[i].Rank);
        }
        Assert.Equal(r.Quotes[0].ForwarderId, r.CheapestForwarderId);
        Assert.Equal(r.Quotes[0].Mode, r.CheapestMode);
    }

    [Fact]
    public void Mode_filter_limits_quotes_and_reports_skipped_forwarders()
    {
        var req = TwoParcels();
        req.Mode = "sea";
        var r = TestCatalog.Engine().Quote(req);
        Assert.All(r.Quotes, q => Assert.Equal("sea", q.Mode));
        Assert.Contains(r.Skipped, s => s.ForwarderId == "caroni-consolidators" && s.Mode == "sea");
    }

    [Fact]
    public void Origin_filter_skips_forwarders_that_do_not_collect_there()
    {
        var req = TwoParcels();
        req.Origin = "New York";
        var r = TestCatalog.Engine().Quote(req);
        Assert.All(r.Quotes, q => Assert.Equal("caroni-consolidators", q.ForwarderId));
        Assert.Contains(r.Skipped, s => s.ForwarderId == "gulfstream-cargo");
    }

    [Fact]
    public void Forwarder_filter_restricts_the_comparison()
    {
        var req = TwoParcels();
        req.Forwarders = new() { "island-link-freight" };
        var r = TestCatalog.Engine().Quote(req);
        Assert.Equal(2, r.Quotes.Count);
        Assert.All(r.Quotes, q => Assert.Equal("island-link-freight", q.ForwarderId));
    }
}

public class LandedCostHandoffTests
{
    [Fact]
    public void Cif_includes_item_insurance_base_freight_and_fuel_but_not_handling()
    {
        var r = TestCatalog.Engine().Quote(new QuoteRequest { Insure = true, Parcels = new() { TestCatalog.Box(30, 30, 30, 8, value: 200) } });
        foreach (var q in r.Quotes)
        {
            var c = q.Separate[0].Charges;
            var h = q.LandedCostHandoff;
            Assert.Equal(c.BaseFreight + c.FuelSurcharge, h.FreightUsd);
            Assert.Equal(Money.Round2(200 + c.Insurance + h.FreightUsd), h.CifUsd);
            Assert.Equal(Money.Round2(h.CifUsd * 6.7716m), h.CifTtd);
            Assert.Equal(Money.Round2(h.FreightUsd * 6.7716m), h.FreightTtd);
            Assert.Equal(c.HandlingFee, h.FeesOutsideCifUsd);
            Assert.Null(h.Customs);
        }
    }

    [Fact]
    public void Customs_estimate_follows_the_landedtt_formula()
    {
        var r = TestCatalog.Engine().Quote(new QuoteRequest
        {
            LandedCost = new LandedCostInput { DutyPct = 20 },
            Parcels = new() { TestCatalog.Box(30, 30, 30, 8, value: 80) },
        });
        foreach (var q in r.Quotes)
        {
            var h = q.LandedCostHandoff;
            var c = h.Customs!;
            Assert.Equal(7m, c.OptPct);
            Assert.Equal(12.5m, c.VatPct);
            Assert.Equal(Money.Round2(h.CifTtd * 0.20m), c.DutyTtd);
            Assert.Equal(Money.Round2(h.CifTtd * 0.07m), c.OptTtd);
            Assert.Equal(Money.Round2((h.CifTtd + c.DutyTtd + c.OptTtd) * 0.125m), c.VatTtd);
            Assert.Equal(c.DutyTtd + c.OptTtd + c.VatTtd, c.TotalTaxesTtd);
        }
    }

    [Fact]
    public void Multi_parcel_handoff_uses_the_consolidated_shipment()
    {
        var r = TestCatalog.Engine().Quote(TestCatalog.Request(
            TestCatalog.Box(50, 40, 30, 4, value: 120),
            TestCatalog.Box(20, 20, 20, 2, value: 30)));
        foreach (var q in r.Quotes)
        {
            Assert.Equal("consolidated", q.LandedCostHandoff.ShipmentOption);
            Assert.Equal(150m, q.LandedCostHandoff.ItemValueUsd);
            Assert.Equal(q.Consolidated.Charges.BaseFreight + q.Consolidated.Charges.FuelSurcharge, q.LandedCostHandoff.FreightUsd);
        }
    }
}

public class ValidationTests
{
    private static IReadOnlyList<string> Errors(QuoteRequest r)
    {
        var ex = Assert.Throws<ValidationException>(() => TestCatalog.Engine().Quote(r));
        return ex.Errors;
    }

    [Fact]
    public void Empty_parcel_list_is_rejected()
    {
        Assert.Contains(Errors(new QuoteRequest()), e => e.Contains("at least one parcel"));
    }

    [Fact]
    public void Missing_or_non_positive_weight_is_rejected()
    {
        Assert.Contains(Errors(TestCatalog.Request(new ParcelInput())), e => e.Contains("weight is required"));
        Assert.Contains(Errors(TestCatalog.Request(TestCatalog.Box(10, 10, 10, 0))), e => e.Contains("greater than zero"));
    }

    [Fact]
    public void Partial_dimensions_are_rejected()
    {
        var p = new ParcelInput { Length = 10, Weight = 2 };
        Assert.Contains(Errors(TestCatalog.Request(p)), e => e.Contains("together"));
    }

    [Fact]
    public void Unknown_units_are_rejected()
    {
        var p = TestCatalog.Box(10, 10, 10, 2, "mm", "oz");
        var errors = Errors(TestCatalog.Request(p));
        Assert.Contains(errors, e => e.Contains("dimension_unit"));
        Assert.Contains(errors, e => e.Contains("weight_unit"));
    }

    [Fact]
    public void Unknown_origin_lists_known_origins()
    {
        var req = TestCatalog.Request(TestCatalog.Box(10, 10, 10, 2));
        req.Origin = "London";
        Assert.Contains(Errors(req), e => e.Contains("known origins") && e.Contains("miami"));
    }

    [Fact]
    public void Invalid_mode_destination_fx_and_forwarder_are_rejected()
    {
        var req = TestCatalog.Request(TestCatalog.Box(10, 10, 10, 2));
        req.Mode = "rail";
        req.Destination = "grenada";
        req.FxRate = 0;
        req.Forwarders = new() { "nobody" };
        var errors = Errors(req);
        Assert.Equal(4, errors.Count);
    }

    [Fact]
    public void Catalog_rejects_invalid_rate_cards()
    {
        var path = Path.GetTempFileName();
        try
        {
            File.WriteAllText(path, """
                {"forwarders":[{"id":"x","name":"x","origins":["miami"],"rate_cards":[{"mode":"air","billing_unit":"lb","dim_divisor":0,"tiers":[{"up_to":null,"rate_per_unit":1}]}]}]}
                """);
            Assert.Throws<InvalidDataException>(() => RateCatalog.Load(path));
        }
        finally
        {
            File.Delete(path);
        }
    }

    [Fact]
    public void Bundled_catalog_labels_rates_as_examples()
    {
        var c = TestCatalog.Load();
        Assert.Equal("example", c.RatesLabel);
        Assert.Contains("not any forwarder", c.Disclaimer);
        Assert.Equal(6.7716m, c.DefaultFxUsdTtd);
    }
}

public class ApiTests : IClassFixture<WebApplicationFactory<Program>>
{
    private readonly HttpClient _client;

    public ApiTests(WebApplicationFactory<Program> factory) => _client = factory.CreateClient();

    private static StringContent Json(string body) => new(body, Encoding.UTF8, "application/json");

    [Fact]
    public async Task Health_and_readiness_endpoints_respond()
    {
        var health = await _client.GetAsync("/healthz");
        Assert.Equal(HttpStatusCode.OK, health.StatusCode);
        Assert.Contains("\"ok\"", await health.Content.ReadAsStringAsync());

        var ready = await _client.GetFromJsonAsync<JsonElement>("/readyz");
        Assert.Equal(4, ready.GetProperty("forwarders").GetInt32());
    }

    [Fact]
    public async Task Forwarders_endpoint_lists_rate_cards()
    {
        var doc = await _client.GetFromJsonAsync<JsonElement>("/api/v1/freight/forwarders");
        Assert.Equal("example", doc.GetProperty("rates_label").GetString());
        Assert.Equal(4, doc.GetProperty("forwarders").GetArrayLength());
        Assert.Equal(139, doc.GetProperty("forwarders")[0].GetProperty("rate_cards")[0].GetProperty("dim_divisor").GetDecimal());
    }

    [Fact]
    public async Task Quote_endpoint_returns_ranked_snake_case_quotes()
    {
        var response = await _client.PostAsync("/api/v1/freight/quotes", Json("""
            {"origin":"Miami","parcels":[{"length":50,"width":40,"height":30,"weight":4,"declared_value_usd":120},
             {"length":16,"width":12,"height":10,"dimension_unit":"in","weight":6,"weight_unit":"lb","declared_value_usd":60}]}
            """));
        Assert.Equal(HttpStatusCode.OK, response.StatusCode);
        var doc = JsonDocument.Parse(await response.Content.ReadAsStringAsync()).RootElement;
        var quotes = doc.GetProperty("quotes");
        Assert.Equal(7, quotes.GetArrayLength());
        Assert.Equal(1, quotes[0].GetProperty("rank").GetInt32());
        Assert.True(quotes[0].GetProperty("comparison_total_usd").GetDecimal() <= quotes[6].GetProperty("comparison_total_usd").GetDecimal());
        Assert.True(quotes[0].GetProperty("landed_cost_handoff").GetProperty("cif_ttd").GetDecimal() > 0);
    }

    [Fact]
    public async Task Invalid_input_returns_400_with_details()
    {
        var response = await _client.PostAsync("/api/v1/freight/quotes", Json("""{"parcels":[{"weight":-1,"length":3}]}"""));
        Assert.Equal(HttpStatusCode.BadRequest, response.StatusCode);
        var doc = JsonDocument.Parse(await response.Content.ReadAsStringAsync()).RootElement;
        Assert.Equal("validation failed", doc.GetProperty("error").GetString());
        Assert.Equal(2, doc.GetProperty("details").GetArrayLength());
    }

    [Fact]
    public async Task Malformed_json_returns_400()
    {
        var response = await _client.PostAsync("/api/v1/freight/quotes", Json("{bad"));
        Assert.Equal(HttpStatusCode.BadRequest, response.StatusCode);
        Assert.Contains("invalid JSON", await response.Content.ReadAsStringAsync());
    }

    [Fact]
    public async Task Unknown_route_returns_404_json()
    {
        var response = await _client.GetAsync("/nope");
        Assert.Equal(HttpStatusCode.NotFound, response.StatusCode);
        Assert.Contains("not found", await response.Content.ReadAsStringAsync());
    }
}

public class CliTests
{
    [Fact]
    public void Table_output_lists_ranked_quotes_and_cif_handoff()
    {
        var r = TestCatalog.Engine().Quote(TestCatalog.Request(TestCatalog.Box(50, 40, 30, 4, value: 120)));
        var table = Cli.RenderTable(r);
        Assert.Contains("CIF handoff", table);
        Assert.Contains("tradewind-ocean", table);
        Assert.Contains("Example rate cards", table);
    }

    [Fact]
    public void Cli_commands_are_detected_but_serve_starts_the_host()
    {
        Assert.True(Cli.IsCliInvocation(new[] { "quote" }));
        Assert.True(Cli.IsCliInvocation(new[] { "--healthcheck" }));
        Assert.False(Cli.IsCliInvocation(new[] { "serve" }));
        Assert.False(Cli.IsCliInvocation(Array.Empty<string>()));
    }
}
