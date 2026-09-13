/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Identities_Credentials_Client_SecretInputs */

const en_identities_credentials_client_secret = /** @type {(inputs: Identities_Credentials_Client_SecretInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Client secret`)
};

const en_xa2_identities_credentials_client_secret = /** @type {(inputs: Identities_Credentials_Client_SecretInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Çłìèñť šèçŕèť ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "Client secret" |
*
* @param {Identities_Credentials_Client_SecretInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_credentials_client_secret = /** @type {((inputs?: Identities_Credentials_Client_SecretInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Identities_Credentials_Client_SecretInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_identities_credentials_client_secret(inputs)
	return en_identities_credentials_client_secret(inputs)
});