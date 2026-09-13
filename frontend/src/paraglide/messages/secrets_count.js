/* eslint-disable */
import * as registry from '../registry.js'
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{ count: NonNullable<unknown> }} Secrets_CountInputs */

const en_secrets_count = /** @type {(inputs: Secrets_CountInputs) => LocalizedString} */ (i) => {const n = registry.plural("en", i?.count, {});
	if (n === "one") return /** @type {LocalizedString} */ (`${i?.count} key`);
	if (n === "other") return /** @type {LocalizedString} */ (`${i?.count} keys`);
	return /** @type {LocalizedString} */ ("secrets_count");
};

const en_xa2_secrets_count = /** @type {(inputs: Secrets_CountInputs) => LocalizedString} */ (i) => {const n = registry.plural("en-XA", i?.count, {});
	if (n === "one") return /** @type {LocalizedString} */ (`[${i?.count} ķèý ъеz]`);
	if (n === "other") return /** @type {LocalizedString} */ (`[${i?.count} ķèýš ъеz]`);
	return /** @type {LocalizedString} */ ("secrets_count");
};

/**
* | n | output |
* | --- | --- |
* | "one" | "{count} key" |
* | "other" | "{count} keys" |
*
* @param {Secrets_CountInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_count = /** @type {((inputs: Secrets_CountInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secrets_CountInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secrets_count(inputs)
	return en_secrets_count(inputs)
});