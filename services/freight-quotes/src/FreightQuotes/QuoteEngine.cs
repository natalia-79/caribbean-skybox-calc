namespace FreightQuotes;

/// <summary>A parcel normalised to centimetres, kilograms and pounds.</summary>
public sealed record NormalizedParcel(
    string Ref,
    decimal LengthCm,
    decimal WidthCm,
    decimal HeightCm,
    decimal WeightKg,
    decimal WeightLb,
    decimal DeclaredValueUsd,
    bool DimensionsSupplied)
{
    public decimal VolumeCm3 => LengthCm * WidthCm * HeightCm;
}

public sealed class QuoteEngine
{
    public const int MaxParcels = 50;
    public const decimal DefaultDutyPct = 20m;
    public const decimal DefaultOptPct = 7m;
    public const decimal DefaultVatPct = 12.5m;

    private readonly RateCatalog _catalog;

    public QuoteEngine(RateCatalog catalog) => _catalog = catalog;

    public RateCatalog Catalog => _catalog;

    public QuoteResponse Quote(QuoteRequest request)
    {
        var errors = new List<string>();
        var parcels = NormalizeParcels(request.Parcels, errors);

        var origin = string.IsNullOrWhiteSpace(request.Origin) ? "miami" : request.Origin.Trim().ToLowerInvariant();
        var destination = string.IsNullOrWhiteSpace(request.Destination) ? "trinidad" : request.Destination.Trim().ToLowerInvariant();
        if (destination is not ("trinidad" or "tobago")) errors.Add("destination must be trinidad or tobago");

        var mode = string.IsNullOrWhiteSpace(request.Mode) ? "all" : request.Mode.Trim().ToLowerInvariant();
        if (mode is not ("air" or "sea" or "all")) errors.Add("mode must be air, sea or all");

        var fx = request.FxRate ?? _catalog.DefaultFxUsdTtd;
        if (fx <= 0) errors.Add("fx_rate must be greater than zero");

        if (request.Forwarders is { Count: > 0 })
        {
            foreach (var id in request.Forwarders)
            {
                if (!_catalog.Forwarders.Any(f => string.Equals(f.Id, id, StringComparison.OrdinalIgnoreCase)))
                    errors.Add($"unknown forwarder '{id}'");
            }
        }

        if (request.LandedCost is { } lc)
        {
            CheckPct(lc.DutyPct, "landed_cost.duty_pct", errors);
            CheckPct(lc.OptPct, "landed_cost.opt_pct", errors);
            CheckPct(lc.VatPct, "landed_cost.vat_pct", errors);
        }

        if (errors.Count == 0 && !_catalog.Forwarders.Any(f => Serves(f, origin)))
        {
            errors.Add($"no forwarder collects from origin '{origin}'; known origins: {string.Join(", ", _catalog.KnownOrigins())}");
        }

        if (errors.Count > 0) throw new ValidationException(errors);

        var insured = request.Insure ?? false;
        var modes = mode == "all" ? new[] { "air", "sea" } : new[] { mode };
        var quotes = new List<ForwarderQuote>();
        var skipped = new List<SkippedForwarder>();

        foreach (var forwarder in _catalog.Forwarders)
        {
            if (request.Forwarders is { Count: > 0 } &&
                !request.Forwarders.Any(id => string.Equals(id, forwarder.Id, StringComparison.OrdinalIgnoreCase)))
            {
                continue;
            }
            if (!Serves(forwarder, origin))
            {
                skipped.Add(new SkippedForwarder { ForwarderId = forwarder.Id, Mode = "", Reason = $"does not collect from {origin}" });
                continue;
            }
            foreach (var m in modes)
            {
                var card = forwarder.CardFor(m);
                if (card is null)
                {
                    if (mode != "all")
                        skipped.Add(new SkippedForwarder { ForwarderId = forwarder.Id, Mode = m, Reason = $"does not offer {m} freight" });
                    continue;
                }
                quotes.Add(QuoteCard(forwarder, card, parcels, insured, fx, destination, request.LandedCost));
            }
        }

        quotes = quotes
            .OrderBy(q => q.ComparisonTotalUsd)
            .ThenBy(q => q.ForwarderId, StringComparer.Ordinal)
            .ThenBy(q => q.Mode, StringComparer.Ordinal)
            .ToList();
        for (var i = 0; i < quotes.Count; i++) quotes[i].Rank = i + 1;

        var response = new QuoteResponse
        {
            Origin = origin,
            Destination = destination,
            Mode = mode,
            Insured = insured,
            FxRate = fx,
            RatesLabel = _catalog.RatesLabel,
            Disclaimer = _catalog.Disclaimer,
            Parcels = parcels.Select(p => new ParcelSummary
            {
                Ref = p.Ref,
                LengthCm = Money.Round2(p.LengthCm),
                WidthCm = Money.Round2(p.WidthCm),
                HeightCm = Money.Round2(p.HeightCm),
                ActualWeightKg = Money.Round3(p.WeightKg),
                ActualWeightLb = Money.Round3(p.WeightLb),
                DeclaredValueUsd = p.DeclaredValueUsd,
                DimensionsSupplied = p.DimensionsSupplied,
            }).ToList(),
            TotalDeclaredValueUsd = parcels.Sum(p => p.DeclaredValueUsd),
            Quotes = quotes,
            Skipped = skipped,
        };
        if (quotes.Count > 0)
        {
            response.CheapestForwarderId = quotes[0].ForwarderId;
            response.CheapestMode = quotes[0].Mode;
        }
        return response;
    }

    private static bool Serves(Forwarder f, string origin) =>
        f.Origins.Any(o => string.Equals(o.Trim(), origin, StringComparison.OrdinalIgnoreCase));

    private static void CheckPct(decimal? value, string name, List<string> errors)
    {
        if (value is { } v && (v < 0 || v > 100)) errors.Add($"{name} must be between 0 and 100");
    }

    private static List<NormalizedParcel> NormalizeParcels(List<ParcelInput>? input, List<string> errors)
    {
        var result = new List<NormalizedParcel>();
        if (input is null || input.Count == 0)
        {
            errors.Add("parcels must contain at least one parcel");
            return result;
        }
        if (input.Count > MaxParcels)
        {
            errors.Add($"parcels cannot contain more than {MaxParcels} parcels");
            return result;
        }

        for (var i = 0; i < input.Count; i++)
        {
            var p = input[i];
            var label = $"parcels[{i}]";
            var before = errors.Count;

            var dimUnit = string.IsNullOrWhiteSpace(p.DimensionUnit) ? "cm" : p.DimensionUnit.Trim().ToLowerInvariant();
            if (!Units.IsLengthUnit(dimUnit)) errors.Add($"{label}.dimension_unit must be cm or in");
            var weightUnit = string.IsNullOrWhiteSpace(p.WeightUnit) ? "kg" : p.WeightUnit.Trim().ToLowerInvariant();
            if (!Units.IsWeightUnit(weightUnit)) errors.Add($"{label}.weight_unit must be kg or lb");

            if (p.Weight is null) errors.Add($"{label}.weight is required");
            else if (p.Weight <= 0) errors.Add($"{label}.weight must be greater than zero");
            else if (p.Weight > 2000) errors.Add($"{label}.weight is above the 2000 kg/lb limit for parcel quotes");

            var dims = new[] { p.Length, p.Width, p.Height };
            var supplied = dims.Count(d => d is not null);
            if (supplied is 1 or 2) errors.Add($"{label} must supply length, width and height together");
            if (dims.Any(d => d is <= 0)) errors.Add($"{label} dimensions must be greater than zero");
            if (dims.Any(d => d is > 400)) errors.Add($"{label} dimensions are above the 400 cm/in limit for parcel quotes");

            if (p.DeclaredValueUsd is < 0) errors.Add($"{label}.declared_value_usd cannot be negative");
            if (p.DeclaredValueUsd is > 1_000_000) errors.Add($"{label}.declared_value_usd is above the 1,000,000 USD limit");

            if (errors.Count != before) continue;

            var hasDims = supplied == 3;
            var l = hasDims ? Units.LengthTo(p.Length!.Value, dimUnit, "cm") : 0;
            var w = hasDims ? Units.LengthTo(p.Width!.Value, dimUnit, "cm") : 0;
            var h = hasDims ? Units.LengthTo(p.Height!.Value, dimUnit, "cm") : 0;
            var kg = Units.WeightTo(p.Weight!.Value, weightUnit, "kg");
            var lb = Units.WeightTo(p.Weight!.Value, weightUnit, "lb");
            var reference = string.IsNullOrWhiteSpace(p.Ref) ? $"P{i + 1}" : p.Ref.Trim();
            result.Add(new NormalizedParcel(reference, l, w, h, kg, lb, Money.Round2(p.DeclaredValueUsd ?? 0), hasDims));
        }
        return result;
    }

    /// <summary>Volumetric weight of a parcel in the card's billing unit.</summary>
    public static decimal VolumetricWeight(NormalizedParcel parcel, RateCard card)
    {
        if (!parcel.DimensionsSupplied) return 0;
        var lengthUnit = Units.LengthUnitForWeight(card.BillingUnit);
        var volume = Units.VolumeTo(parcel.VolumeCm3, "cm", lengthUnit);
        return volume / card.DimDivisor;
    }

    private static decimal ActualWeight(NormalizedParcel parcel, RateCard card) =>
        card.BillingUnit == "kg" ? parcel.WeightKg : parcel.WeightLb;

    private ForwarderQuote QuoteCard(
        Forwarder forwarder,
        RateCard card,
        List<NormalizedParcel> parcels,
        bool insured,
        decimal fx,
        string destination,
        LandedCostInput? landedCost)
    {
        var separate = new List<ParcelCharge>();
        foreach (var p in parcels)
        {
            var actual = ActualWeight(p, card);
            var volumetric = VolumetricWeight(p, card);
            var chargeable = Math.Max(actual, volumetric);
            var billed = card.RoundingIncrement > 0 ? Money.CeilToStep(chargeable, card.RoundingIncrement) : chargeable;
            var tier = card.TierFor(billed);
            separate.Add(new ParcelCharge
            {
                Ref = p.Ref,
                ActualWeight = Money.Round3(actual),
                VolumetricWeight = Money.Round3(volumetric),
                ChargeableWeight = Money.Round3(chargeable),
                BilledWeight = Money.Round3(billed),
                DimensionalWeightApplied = volumetric > actual,
                RatePerUnit = tier.RatePerUnit,
                Charges = Price(card, billed, tier.RatePerUnit, p.DeclaredValueUsd, insured, fx, consolidationFee: 0),
            });
        }

        var totalActual = parcels.Sum(p => ActualWeight(p, card));
        var totalVolumetric = parcels.Sum(p => VolumetricWeight(p, card));
        var totalChargeable = Math.Max(totalActual, totalVolumetric);
        var totalBilled = card.RoundingIncrement > 0 ? Money.CeilToStep(totalChargeable, card.RoundingIncrement) : totalChargeable;
        var consolidatedTier = card.TierFor(totalBilled);
        var declared = parcels.Sum(p => p.DeclaredValueUsd);
        var consolidated = new ConsolidatedCharge
        {
            ParcelCount = parcels.Count,
            ActualWeight = Money.Round3(totalActual),
            VolumetricWeight = Money.Round3(totalVolumetric),
            ChargeableWeight = Money.Round3(totalChargeable),
            BilledWeight = Money.Round3(totalBilled),
            DimensionalWeightApplied = totalVolumetric > totalActual,
            RatePerUnit = consolidatedTier.RatePerUnit,
            Charges = Price(card, totalBilled, consolidatedTier.RatePerUnit, declared, insured, fx,
                consolidationFee: parcels.Count > 1 ? card.ConsolidationFee : 0),
        };

        var separateTotal = separate.Sum(s => s.Charges.TotalUsd);
        var consolidatedTotal = consolidated.Charges.TotalUsd;
        var savings = separateTotal - consolidatedTotal;

        var multi = parcels.Count > 1;
        var comparison = multi ? consolidatedTotal : separateTotal;
        var handoff = BuildHandoff(parcels, separate, consolidated, multi, declared, fx, landedCost);

        var notes = new List<string>
        {
            $"Chargeable weight is the greater of actual and volumetric weight (L x W x H / {card.DimDivisor:0.##}), billed in {card.BillingUnit}.",
        };
        if (parcels.Any(p => !p.DimensionsSupplied))
            notes.Add("Parcels without dimensions are billed on actual weight.");
        if (multi)
            notes.Add("Consolidated volumetric weight is the sum of each parcel's volumetric weight; one minimum charge and one handling fee apply.");
        if (destination == "tobago")
            notes.Add("Tobago local delivery fees are not included and sit outside the customs assessment.");

        return new ForwarderQuote
        {
            ForwarderId = forwarder.Id,
            ForwarderName = forwarder.Name,
            Mode = card.Mode,
            BillingUnit = card.BillingUnit,
            DimDivisor = card.DimDivisor,
            DimDivisorUnit = card.BillingUnit == "kg" ? "cm3/kg" : "in3/lb",
            TransitDaysMin = card.TransitDaysMin,
            TransitDaysMax = card.TransitDaysMax,
            Separate = separate,
            Consolidated = consolidated,
            Consolidation = new ConsolidationSavings
            {
                SeparateTotalUsd = separateTotal,
                ConsolidatedTotalUsd = consolidatedTotal,
                SavingsUsd = savings,
                SavingsTtd = Money.UsdToTtd(savings, fx),
                SavingsPct = separateTotal > 0 ? Money.Round2(savings / separateTotal * 100) : 0,
            },
            ComparisonTotalUsd = comparison,
            ComparisonTotalTtd = Money.UsdToTtd(comparison, fx),
            LandedCostHandoff = handoff,
            Notes = notes,
        };
    }

    private static ChargeBreakdown Price(
        RateCard card, decimal billed, decimal rate, decimal declaredValue, bool insured, decimal fx, decimal consolidationFee)
    {
        var raw = Money.Round2(billed * rate);
        var minimumApplied = raw < card.MinimumCharge;
        var basis = minimumApplied ? card.MinimumCharge : raw;
        var fuel = Money.Round2(basis * card.FuelSurchargePct / 100);
        var insurance = 0m;
        if (insured && declaredValue > 0)
        {
            insurance = Math.Max(card.InsuranceMinimum, Money.Round2(declaredValue * card.InsurancePct / 100));
        }
        var total = basis + fuel + card.HandlingFee + consolidationFee + insurance;
        return new ChargeBreakdown
        {
            BaseFreight = basis,
            MinimumApplied = minimumApplied,
            FuelSurcharge = fuel,
            HandlingFee = card.HandlingFee,
            ConsolidationFee = consolidationFee,
            Insurance = insurance,
            TotalUsd = Money.Round2(total),
            TotalTtd = Money.UsdToTtd(total, fx),
        };
    }

    private static LandedCostHandoff BuildHandoff(
        List<NormalizedParcel> parcels,
        List<ParcelCharge> separate,
        ConsolidatedCharge consolidated,
        bool multi,
        decimal declared,
        decimal fx,
        LandedCostInput? landedCost)
    {
        decimal insurance;
        decimal freight;
        decimal outside;
        if (multi)
        {
            insurance = consolidated.Charges.Insurance;
            freight = consolidated.Charges.BaseFreight + consolidated.Charges.FuelSurcharge;
            outside = consolidated.Charges.HandlingFee + consolidated.Charges.ConsolidationFee;
        }
        else
        {
            var c = separate[0].Charges;
            insurance = c.Insurance;
            freight = c.BaseFreight + c.FuelSurcharge;
            outside = c.HandlingFee + c.ConsolidationFee;
        }

        freight = Money.Round2(freight);
        var cifUsd = Money.Round2(declared + insurance + freight);
        var handoff = new LandedCostHandoff
        {
            ShipmentOption = multi ? "consolidated" : "single",
            ItemValueUsd = Money.Round2(declared),
            InsuranceUsd = insurance,
            FreightUsd = freight,
            FreightTtd = Money.UsdToTtd(freight, fx),
            CifUsd = cifUsd,
            FxRate = fx,
            CifTtd = Money.UsdToTtd(cifUsd, fx),
            FeesOutsideCifUsd = Money.Round2(outside),
        };

        if (landedCost is not null)
        {
            var dutyPct = landedCost.DutyPct ?? DefaultDutyPct;
            var optPct = landedCost.OptPct ?? DefaultOptPct;
            var vatPct = landedCost.VatPct ?? DefaultVatPct;
            var cifTtd = handoff.CifTtd;
            var duty = Money.Round2(cifTtd * dutyPct / 100);
            var opt = Money.Round2(cifTtd * optPct / 100);
            var vat = Money.Round2((cifTtd + duty + opt) * vatPct / 100);
            handoff.Customs = new CustomsEstimate
            {
                DutyPct = dutyPct,
                OptPct = optPct,
                VatPct = vatPct,
                DutyTtd = duty,
                OptTtd = opt,
                VatTtd = vat,
                TotalTaxesTtd = duty + opt + vat,
            };
        }
        return handoff;
    }
}
