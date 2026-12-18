import { ClosingCtaSection } from "@/components/marketing/sections/ClosingCtaSection";
import { FeatureMatrixSection } from "@/components/marketing/sections/FeatureMatrixSection";
import { LandingFaqSection } from "@/components/marketing/sections/LandingFaqSection";
import { PricingCalculatorSection } from "@/components/marketing/sections/PricingCalculatorSection";

export default function PricingPage() {
  return (
    <>
      <PricingCalculatorSection showCalculator compactHeading={false} />
      <FeatureMatrixSection />
      <LandingFaqSection />
      <ClosingCtaSection />
    </>
  );
}
