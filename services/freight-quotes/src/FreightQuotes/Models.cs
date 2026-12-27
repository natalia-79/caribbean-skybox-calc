using System.Text.Json.Serialization;

namespace FreightQuotes;

/// <summary>Raised when a request fails validation. The messages are safe to return to the caller.</summary>
public sealed class ValidationException : Exception
{
    public IReadOnlyList<string> Errors { get; }

    public ValidationException(IReadOnlyList<string> errors)
        : base(string.Join("; ", errors))
    {
        Errors = errors;
    }

    public ValidationException(string error) : this(new[] { error }) { }
}

public sealed class ParcelInput
{
    public string? Ref { get; set; }
    public decimal? Length { get; set; }
    public decimal? Width { get; set; }
    public decimal? Height { get; set; }

    /// <summary>"cm" (default) or "in".</summary>
    public string? DimensionUnit { get; set; }

    public decimal? Weight { get; set; }

    /// <summary>"kg" (default) or "lb".</summary>
    public string? WeightUnit { get; set; }

    public decimal? DeclaredValueUsd { get; set; }
}

public sealed class LandedCostInput
{
    public decimal? DutyPct { get; set; }
    public decimal? OptPct { get; set; }
    public decimal? VatPct { get; set; }
}

public sealed class QuoteRequest
{
    public List<ParcelInput>? Parcels { get; set; }

    /// <summary>Collection origin, for example "Miami". Defaults to Miami.</summary>
    public string? Origin { get; set; }

    /// <summary>"trinidad" (default) or "tobago". Recorded on the quote; local Tobago fees are outside freight.</summary>
    public string? Destination { get; set; }

    /// <summary>"air", "sea" or "all" (default).</summary>
    public string? Mode { get; set; }

    /// <summary>Optional insurance; when true each quote includes the forwarder's insurance charge.</summary>
    public bool? Insure { get; set; }

    /// <summary>USD to TTD rate. Defaults to the catalog default (Central Bank selling rate 6.7716).</summary>
    public decimal? FxRate { get; set; }

    /// <summary>Restrict the comparison to these forwarder ids.</summary>
    public List<string>? Forwarders { get; set; }

    /// <summary>When present, customs charges are estimated on the CIF value for each quote.</summary>
    public LandedCostInput? LandedCost { get; set; }
}

public sealed class ParcelSummary
{
    public string Ref { get; set; } = "";
    public decimal LengthCm { get; set; }
    public decimal WidthCm { get; set; }
    public decimal HeightCm { get; set; }
    public decimal ActualWeightKg { get; set; }
    public decimal ActualWeightLb { get; set; }
    public decimal DeclaredValueUsd { get; set; }
    public bool DimensionsSupplied { get; set; }
}

public sealed class ChargeBreakdown
{
    public decimal BaseFreight { get; set; }
    public bool MinimumApplied { get; set; }
    public decimal FuelSurcharge { get; set; }
    public decimal HandlingFee { get; set; }
    public decimal ConsolidationFee { get; set; }
    public decimal Insurance { get; set; }
    public decimal TotalUsd { get; set; }
    public decimal TotalTtd { get; set; }
}

public sealed class ParcelCharge
{
    public string Ref { get; set; } = "";
    public decimal ActualWeight { get; set; }
    public decimal VolumetricWeight { get; set; }
    public decimal ChargeableWeight { get; set; }
    public decimal BilledWeight { get; set; }
    public bool DimensionalWeightApplied { get; set; }
    public decimal RatePerUnit { get; set; }
    public ChargeBreakdown Charges { get; set; } = new();
}

public sealed class ConsolidatedCharge
{
    public int ParcelCount { get; set; }
    public decimal ActualWeight { get; set; }
    public decimal VolumetricWeight { get; set; }
    public decimal ChargeableWeight { get; set; }
    public decimal BilledWeight { get; set; }
    public bool DimensionalWeightApplied { get; set; }
    public decimal RatePerUnit { get; set; }
    public ChargeBreakdown Charges { get; set; } = new();
}

public sealed class ConsolidationSavings
{
    public decimal SeparateTotalUsd { get; set; }
    public decimal ConsolidatedTotalUsd { get; set; }
    public decimal SavingsUsd { get; set; }
    public decimal SavingsTtd { get; set; }
    public decimal SavingsPct { get; set; }
}

public sealed class CustomsEstimate
{
    public decimal DutyPct { get; set; }
    public decimal OptPct { get; set; }
    public decimal VatPct { get; set; }
    public decimal DutyTtd { get; set; }
    public decimal OptTtd { get; set; }
    public decimal VatTtd { get; set; }
    public decimal TotalTaxesTtd { get; set; }
}

/// <summary>Freight figures handed to the landed-cost formula on a CIF basis.</summary>
public sealed class LandedCostHandoff
{
    public string Basis { get; set; } =
        "CIF = item cost + insurance (if paid) + freight, with the fuel surcharge included in freight; handling and consolidation fees are outside CIF.";

    /// <summary>"consolidated" or "separate": which shipment option the handoff uses.</summary>
    public string ShipmentOption { get; set; } = "";

    public decimal ItemValueUsd { get; set; }
    public decimal InsuranceUsd { get; set; }

    /// <summary>Base freight plus fuel surcharge, in USD.</summary>
    public decimal FreightUsd { get; set; }

    public decimal FreightTtd { get; set; }
    public decimal CifUsd { get; set; }
    public decimal FxRate { get; set; }
    public decimal CifTtd { get; set; }
    public decimal FeesOutsideCifUsd { get; set; }

    [JsonIgnore(Condition = JsonIgnoreCondition.WhenWritingNull)]
    public CustomsEstimate? Customs { get; set; }
}

public sealed class ForwarderQuote
{
    public int Rank { get; set; }
    public string ForwarderId { get; set; } = "";
    public string ForwarderName { get; set; } = "";
    public string Mode { get; set; } = "";
    public string BillingUnit { get; set; } = "";
    public decimal DimDivisor { get; set; }
    public string DimDivisorUnit { get; set; } = "";
    public int TransitDaysMin { get; set; }
    public int TransitDaysMax { get; set; }
    public List<ParcelCharge> Separate { get; set; } = new();
    public ConsolidatedCharge Consolidated { get; set; } = new();
    public ConsolidationSavings Consolidation { get; set; } = new();

    /// <summary>Total used for ranking: the consolidated total when there is more than one parcel, otherwise the single shipment total.</summary>
    public decimal ComparisonTotalUsd { get; set; }

    public decimal ComparisonTotalTtd { get; set; }
    public LandedCostHandoff LandedCostHandoff { get; set; } = new();
    public List<string> Notes { get; set; } = new();
}

public sealed class SkippedForwarder
{
    public string ForwarderId { get; set; } = "";
    public string Mode { get; set; } = "";
    public string Reason { get; set; } = "";
}

public sealed class QuoteResponse
{
    public string Origin { get; set; } = "";
    public string Destination { get; set; } = "";
    public string Mode { get; set; } = "";
    public bool Insured { get; set; }
    public decimal FxRate { get; set; }
    public string RatesLabel { get; set; } = "";
    public string Disclaimer { get; set; } = "";
    public List<ParcelSummary> Parcels { get; set; } = new();
    public decimal TotalDeclaredValueUsd { get; set; }
    public List<ForwarderQuote> Quotes { get; set; } = new();
    public List<SkippedForwarder> Skipped { get; set; } = new();

    [JsonIgnore(Condition = JsonIgnoreCondition.WhenWritingNull)]
    public string? CheapestForwarderId { get; set; }

    [JsonIgnore(Condition = JsonIgnoreCondition.WhenWritingNull)]
    public string? CheapestMode { get; set; }
}
