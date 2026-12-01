import hashlib
import importlib.util
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[1]
SPEC = importlib.util.spec_from_file_location('runstead_sbom', ROOT/'scripts/sbom.py')
SBOM = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(SBOM)

class DistributionMetadataTests(unittest.TestCase):
    def test_unreviewed_license_is_not_asserted(self):
        item = SBOM.module_package('SPDXRef-Test', {'Path':'example.invalid/unknown', 'Version':'v1.0.0'})
        self.assertEqual(item['licenseDeclared'], 'NOASSERTION')
        self.assertEqual(item['licenseConcluded'], 'NOASSERTION')
        self.assertEqual(item['downloadLocation'], 'https://proxy.golang.org/example.invalid/unknown/@v/v1.0.0.zip')

    def test_reviewed_license_requires_exact_version_and_content(self):
        inventory = json.loads((ROOT/'configs/dependency-licenses.json').read_text())
        module, approved = next(iter(inventory.items()))
        with tempfile.TemporaryDirectory() as tmp:
            p = Path(tmp)/'LICENSE'
            p.write_text('changed license')
            result = SBOM.module_package('SPDXRef-Test', {'Path':module, 'Version':approved['version'], 'Dir':tmp})
            self.assertEqual(result['licenseDeclared'], 'NOASSERTION')
            with patch.object(SBOM, 'file_sha256', return_value=approved['sha256']):
                self.assertEqual(SBOM.declared_module_license({'Path':module,'Version':approved['version'],'Dir':tmp})[0], approved['license'])
                self.assertEqual(SBOM.declared_module_license({'Path':module,'Version':'v999.0.0','Dir':tmp})[0], 'NOASSERTION')

    def test_typescript_publication_metadata_includes_notices(self):
        package = json.loads((ROOT/'sdk/typescript/package.json').read_text())
        for filename in ('LICENSE','NOTICE'):
            self.assertIn(filename, package['files'])
            self.assertEqual((ROOT/filename).read_bytes(), (ROOT/'sdk/typescript'/filename).read_bytes())
