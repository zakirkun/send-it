import unittest

from adjudicator import AdjudicationInput, adjudicate_deterministic


class TestAdjudicator(unittest.TestCase):
    def test_indonesian_phishing_lure_recommends_block(self) -> None:
        res = adjudicate_deterministic(
            AdjudicationInput(
                quarantine_id="qrn_001",
                workspace_id="ws_1",
                trust_tier="T1",
                sender="alert@bca-fake.xyz",
                subject="Verifikasi perubahan tarif transaksi",
                text_body="Rekening anda terblokir, instal file resi.apk segera.",
                spam_score=7.4,
                ai_phish_score=0.81,
                ai_threat_category="brand_impersonation",
            )
        )
        self.assertEqual(res.recommendation, "block")
        self.assertGreaterEqual(res.confidence, 0.80)
        self.assertIn("BLOKIR", res.explanation_id)

    def test_benign_transactional_invoice_recommends_release(self) -> None:
        res = adjudicate_deterministic(
            AdjudicationInput(
                quarantine_id="qrn_002",
                workspace_id="ws_2",
                trust_tier="T2",
                sender="billing@acme.co.id",
                subject="Invoice #2026-0091 Paid",
                text_body="Thank you, your receipt and faktur are attached.",
                spam_score=4.8,
                ai_phish_score=0.12,
                ai_threat_category="benign",
            )
        )
        self.assertEqual(res.recommendation, "release")
        self.assertGreaterEqual(res.confidence, 0.80)

    def test_ambiguous_t0_message_escalates(self) -> None:
        res = adjudicate_deterministic(
            AdjudicationInput(
                quarantine_id="qrn_003",
                workspace_id="ws_3",
                trust_tier="T0",
                sender="hello@newstartup.io",
                subject="Quick partnership question",
                text_body="Let us connect this week.",
                spam_score=5.6,
                ai_phish_score=0.58,
                ai_threat_category="suspicious",
            )
        )
        self.assertEqual(res.recommendation, "escalate")


if __name__ == "__main__":
    unittest.main()
