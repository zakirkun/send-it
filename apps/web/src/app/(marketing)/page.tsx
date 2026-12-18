import { ClosingCtaSection } from "@/components/marketing/sections/ClosingCtaSection";
import { ComplianceIndonesiaSection } from "@/components/marketing/sections/ComplianceIndonesiaSection";
import { DeveloperHeroSection } from "@/components/marketing/sections/DeveloperHeroSection";
import { DualAudienceSection } from "@/components/marketing/sections/DualAudienceSection";
import { GuardPipelineSection } from "@/components/marketing/sections/GuardPipelineSection";
import { LandingFaqSection } from "@/components/marketing/sections/LandingFaqSection";
import { MtaArchitectureSection } from "@/components/marketing/sections/MtaArchitectureSection";
import { PricingCalculatorSection } from "@/components/marketing/sections/PricingCalculatorSection";
import { ProtocolSpecsStrip } from "@/components/marketing/sections/ProtocolSpecsStrip";

export default function LandingHomePage() {
  return (
    <>
      <DeveloperHeroSection />
      <ProtocolSpecsStrip />
      <GuardPipelineSection showDeepDiveLink />
      <MtaArchitectureSection />
      <DualAudienceSection />
      <ComplianceIndonesiaSection showDetailLink />
      <PricingCalculatorSection showCalculator compactHeading />
      <LandingFaqSection />
      <ClosingCtaSection />
    </>
  );
}
