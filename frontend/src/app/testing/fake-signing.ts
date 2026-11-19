import { Signature, SignatureReason, SignatureState, SigningConfig, SigningInfo, SigningMethod, SigningPlan, SigningScope } from '../core/wails/backend';

/** Het allowed-signers-bestand van de app in de fixtures. */
export const APP_ALLOWED_SIGNERS = 'C:/Users/jan/AppData/Roaming/git-client-mx/allowed_signers';

/** Instellingen voor ondertekenen in één scope; standaard niets ingesteld. */
export function signingConfig(overrides: Partial<SigningConfig> = {}): SigningConfig {

  return { format: '', key: '', sign: false, signSet: false, allowedSigners: '', ...overrides };
}

/** Hoe commits ondertekend worden; standaard niet. */
export function signingInfo(overrides: Partial<SigningInfo> = {}): SigningInfo {

  return {
    global: signingConfig(),
    local: signingConfig(),
    effective: signingConfig(),
    signScope: '',
    method: SigningMethod.SigningOff,
    keyName: '',
    keyFingerprint: '',
    keyProblem: '',
    allowedSignersExists: false,
    allowedSignersHasKey: false,
    appAllowedSigners: APP_ALLOWED_SIGNERS,
    email: 'jan@example.invalid',
    ...overrides,
  };
}

/** Ondertekend met SSH-sleutel id_ed25519 in de repository, zonder allowed signers. */
export function sshSigningInfo(overrides: Partial<SigningInfo> = {}): SigningInfo {

  const local = signingConfig({ format: 'ssh', key: 'C:/Users/jan/.ssh/id_ed25519.pub', sign: true, signSet: true });

  return signingInfo({
    local,
    effective: local,
    signScope: 'local',
    method: SigningMethod.SigningSSH,
    keyName: 'id_ed25519',
    keyFingerprint: 'SHA256:abcdefghijklmnopqrstuvwxyz0123456789ABCDEFG',
    ...overrides,
  });
}

/** Wat een verzoek verandert; standaard niets. */
export function signingPlan(overrides: Partial<SigningPlan> = {}): SigningPlan {

  return { scope: SigningScope.SigningLocal, changes: [], allowedSignersFile: '', allowedSignersLine: '', replacesGPG: false, ...overrides };
}

/** Een SSH-handtekening; standaard geverifieerd, met de eigen sleutel. */
export function signature(overrides: Partial<Signature> = {}): Signature {

  return {
    state: SignatureState.SignatureVerified,
    format: 'ssh',
    reason: SignatureReason.$zero,
    signer: 'jan@example.invalid',
    key: 'SHA256:abcdefghijklmnopqrstuvwxyz0123456789ABCDEFG',
    ownKey: 'id_ed25519',
    ...overrides,
  };
}
