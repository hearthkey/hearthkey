/* eslint-disable */
import * as registry from '../registry.js'
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{ count: NonNullable<unknown> }} Secrets_Version_CountInputs */

const en_secrets_version_count = /** @type {(inputs: Secrets_Version_CountInputs) => LocalizedString} */ (i) => {const n = registry.plural("en", i?.count, {});
	if (n === "one") return /** @type {LocalizedString} */ (`${i?.count} version`);
	if (n === "other") return /** @type {LocalizedString} */ (`${i?.count} versions`);
	return /** @type {LocalizedString} */ ("secrets_version_count");
};

const en_xa2_secrets_version_count = /** @type {(inputs: Secrets_Version_CountInputs) => LocalizedString} */ (i) => {const n = registry.plural("en-XA", i?.count, {});
	if (n === "one") return /** @type {LocalizedString} */ (`[${i?.count} ѵèŕšìòñ ъеz]`);
	if (n === "other") return /** @type {LocalizedString} */ (`[${i?.count} ѵèŕšìòñš ъеz ïṅ]`);
	return /** @type {LocalizedString} */ ("secrets_version_count");
};

/**
* | n | output |
* | --- | --- |
* | "one" | "{count} version" |
* | "other" | "{count} versions" |
*
* @param {Secrets_Version_CountInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_version_count = /** @type {((inputs: Secrets_Version_CountInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secrets_Version_CountInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secrets_version_count(inputs)
	return en_secrets_version_count(inputs)
});