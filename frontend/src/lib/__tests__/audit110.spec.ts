import { describe, it, expect } from 'vitest';
import { parseRecipients } from '../jmap/client';
import { compileSieveScript, createEmptyRule, roundTripsIdentically } from '../utils/sieveGenerator';

describe('parseRecipients (E8)', () => {
  it('découpe plusieurs destinataires séparés par des virgules', () => {
    expect(parseRecipients('a@ex.fr, b@ex.fr')).toEqual([{ email: 'a@ex.fr' }, { email: 'b@ex.fr' }]);
  });

  it('accepte les points-virgules et les espaces superflus', () => {
    expect(parseRecipients('  a@ex.fr ;  b@ex.fr  ')).toEqual([{ email: 'a@ex.fr' }, { email: 'b@ex.fr' }]);
  });

  it('parse la forme « Nom <adresse> »', () => {
    expect(parseRecipients('Boris <boris@mallach.fr>, alice@ex.fr')).toEqual([
      { name: 'Boris', email: 'boris@mallach.fr' },
      { email: 'alice@ex.fr' }
    ]);
  });

  it('ignore les fragments invalides', () => {
    expect(parseRecipients('pasunemail, ok@ex.fr')).toEqual([{ email: 'ok@ex.fr' }]);
    expect(parseRecipients('')).toEqual([]);
  });
});

describe('roundTripsIdentically (E9)', () => {
  it('accepte un script généré par l’éditeur visuel', () => {
    const rule = createEmptyRule();
    rule.name = 'Factures';
    rule.conditions[0].field = 'subject';
    rule.conditions[0].operator = 'contains';
    rule.conditions[0].value = 'Facture';
    rule.actions[0].type = 'fileinto';
    rule.actions[0].value = 'Compta';
    const code = compileSieveScript([rule], { enabled: false, days: 7, subject: '', reason: '' });
    expect(roundTripsIdentically(code)).toBe(true);
  });

  it('refuse un script avec des instructions avancées (elsif)', () => {
    const code = 'require ["fileinto"];\n\nif header :contains "Subject" "x" {\n    fileinto "A";\n} elsif header :contains "Subject" "y" {\n    fileinto "B";\n}\n';
    expect(roundTripsIdentically(code)).toBe(false);
  });

  it('refuse un script avec une condition « not » que le parseur perdrait', () => {
    const code = 'if not header :contains "From" "a@b.c" {\n    fileinto "A";\n}\n';
    expect(roundTripsIdentically(code)).toBe(false);
  });

  it('refuse un script avec une action inconnue (vacation exclue, discard)', () => {
    const code = 'if header :contains "Subject" "x" {\n    discard;\n}\n';
    expect(roundTripsIdentically(code)).toBe(false);
  });
});
