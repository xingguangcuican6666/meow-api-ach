package system_setting

// builtinLegalTemplates returns the editor-provided template text for a
// language family ("en", "zh-CN", "zh-TW" as produced by languageFamily).
// Placeholders {{entity}} and {{contact_email}} are substituted later; other
// languages read the English template.
func builtinLegalTemplates(family string) (agreement string, privacy string) {
	switch family {
	case "zh-CN":
		return legalAgreementZhCN, legalPrivacyZhCN
	case "zh-TW":
		return legalAgreementZhTW, legalPrivacyZhTW
	default:
		return legalAgreementEn, legalPrivacyEn
	}
}

const legalAgreementEn = `## Agreement to these terms

These terms govern your use of the service operated by {{entity}} ("the Service"). By creating an account or using the Service, you agree to these terms. If you do not agree, do not use the Service.

## Accounts

- Provide accurate registration information and keep your credentials and API keys secure.
- You are responsible for all activity that happens under your account.
- We may suspend or terminate accounts that violate these terms or applicable law.

## Acceptable use

You may not use the Service to break the law, infringe intellectual property, distribute malware, attempt unauthorized access, interfere with other users, or resell access without written permission. You are responsible for the prompts, files, and other content you submit, and you must have the right to use them.

## Fees and billing

Paid balances and subscriptions are purchased in advance. Prices, exchange rates, and available models may change, and changes apply to future purchases. Balances and subscription periods are non-refundable except where required by law. Usage is metered according to the pricing published in the Service.

## AI-generated output

Outputs are generated probabilistically and may be inaccurate, incomplete, or unsuitable for your purpose. Review outputs before relying on them, and do not treat them as professional advice.

## Availability and changes

The Service is provided "as is" and "as available" without warranties. Features may be modified, suspended, or discontinued, and we may update these terms. Material changes are announced on this page.

## Limitation of liability

To the maximum extent permitted by law, {{entity}} is not liable for indirect, incidental, special, or consequential damages, or for lost profits or data. Our total liability for any claim is limited to the amount you paid in the twelve months before the claim arose.

## Termination

You may stop using the Service at any time. We may end your access for a material breach, illegal use, or where required by law. The sections on fees, disclaimers, and liability survive termination.

## Contact

Questions about these terms: {{contact_email}}.`

const legalPrivacyEn = `## Scope

This policy explains how {{entity}} collects, uses, shares, and protects personal data when you use the Service.

## Data we collect

- Account data: username, display name, email address, and any sign-in methods you connect.
- Usage data: requests, model names, token counts, timestamps, and billing records.
- Technical data: IP address, device and browser type, and security logs.
- Content you submit: prompts, files, and responses, processed to deliver the request you make.

## How we use data

We use personal data to provide and secure the Service, meter and bill usage, prevent abuse and fraud, troubleshoot problems, and meet legal obligations. We do not sell personal data.

## Sharing

We share data with infrastructure and model providers only as needed to deliver a request, with payment processors to handle payments, and with authorities where the law requires it. Providers are contractually bound to protect the data.

## Retention

Billing and security records are kept for the period the law requires and for resolving disputes. Request content is retained only as long as needed to deliver and debug the Service, or as configured by the administrator.

## Your rights

Depending on where you live, you may ask for access to, correction of, export of, or deletion of your personal data, or object to certain processing. Contact {{contact_email}} to exercise these rights.

## Security

We use access controls, encryption in transit, and monitoring to protect data. No system is perfectly secure; please report suspected issues to {{contact_email}}.

## Changes

We may update this policy and will post changes on this page. Continuing to use the Service after an update means you accept the revised policy.`

const legalAgreementZhCN = `## 条款的同意

本条款适用于您对 {{entity}} 运营的服务（以下简称“本服务”）的使用。您创建账户或使用本服务，即表示同意本条款；如不同意，请勿使用本服务。

## 账户

- 请提供真实、准确的注册信息，并妥善保管您的密码和 API 密钥。
- 您需要对账户下发生的一切行为负责。
- 对于违反本条款或适用法律的账户，我们可暂停或终止其服务。

## 使用规范

不得利用本服务从事违法活动、侵犯知识产权、传播恶意软件、尝试未经授权的访问、干扰其他用户，或未经书面许可转售服务。您对所提交的提示词、文件等内容负责，并须确保有权使用。

## 费用与计费

付费额度与订阅需预先购买。价格、汇率及可用模型可能调整，调整适用于之后的购买。除法律另有规定外，额度与订阅期不予退款。用量按服务中公布的价格计量。

## AI 生成内容

生成结果具有概率性，可能不准确、不完整或不符合您的用途。请在使用前自行审核，且不得将其视为专业意见。

## 可用性与变更

本服务按“现状”和“现有可用”提供，不作任何担保。我们可能修改、暂停或停止部分功能，并可能更新本条款；重大变更将在本页面公告。

## 责任限制

在法律允许的最大范围内，{{entity}} 不对间接、附带、特殊或后果性损害，以及利润或数据损失承担责任。对于任何索赔，我们的全部责任以索赔发生前十二个月内您已支付的金额为限。

## 终止

您可随时停止使用本服务。如发生重大违约、违法使用或法律要求，我们可终止您的访问权限。费用、免责与责任限制条款在终止后继续有效。

## 联系方式

有关本条款的问题，请联系：{{contact_email}}。`

const legalPrivacyZhCN = `## 适用范围

本政策说明 {{entity}} 在您使用本服务时如何收集、使用、共享和保护个人信息。

## 我们收集的信息

- 账户信息：用户名、显示名称、电子邮箱，以及您主动关联的登录方式。
- 使用信息：请求记录、模型名称、Token 数量、时间戳与账单记录。
- 技术信息：IP 地址、设备与浏览器类型、安全日志。
- 您提交的内容：提示词、文件及生成结果，仅用于完成您的请求。

## 信息的使用

我们使用个人信息来提供并保障本服务、计量并结算用量、防范滥用与欺诈、排查故障以及履行法律义务。我们不会出售个人信息。

## 共享

我们仅在完成请求所必需的范围内向基础设施与模型服务商提供数据，向支付服务商提供完成支付所需信息，并在法律要求时向主管部门提供。服务商负有合同约定的数据保护义务。

## 保存期限

账单与安全记录按法律要求的期限保存并用于争议处理。请求内容仅在提供服务与排查问题所需的期间内保存，或按管理员的配置保存。

## 您的权利

根据您所在地的法律，您可能有权查阅、更正、导出或删除个人信息，或反对某些处理。请通过 {{contact_email}} 行使上述权利。

## 安全

我们通过访问控制、传输加密与监控保护数据。任何系统都无法做到绝对安全；如发现疑似问题，请告知 {{contact_email}}。

## 变更

我们可能更新本政策并在本页面公示。更新后继续使用本服务，即表示您接受修订后的政策。`

const legalAgreementZhTW = `## 條款的同意

本條款適用於您對 {{entity}} 所營運之服務（以下稱「本服務」）的使用。您建立帳戶或使用本服務，即表示同意本條款；如不同意，請勿使用本服務。

## 帳戶

- 請提供真實、準確的註冊資訊，並妥善保管您的密碼與 API 金鑰。
- 您須對帳戶下發生的一切行為負責。
- 對於違反本條款或適用法律的帳戶，我們得暫停或終止其服務。

## 使用規範

不得利用本服務從事違法活動、侵害智慧財產權、散布惡意程式、嘗試未經授權的存取、干擾其他使用者，或未經書面許可轉售服務。您對所提交的提示詞、檔案等內容負責，並須確保有權使用。

## 費用與計費

付費額度與訂閱須預先購買。價格、匯率及可用模型可能調整，調整適用於之後的購買。除法律另有規定外，額度與訂閱期不予退款。用量依服務中公布的價格計量。

## AI 生成內容

生成結果具有機率性，可能不準確、不完整或不符合您的用途。請在使用前自行審核，且不得視為專業意見。

## 可用性與變更

本服務依「現狀」及「現有可用」提供，不作任何擔保。我們可能修改、暫停或停止部分功能，並可能更新本條款；重大變更將於本頁面公告。

## 責任限制

在法律允許的最大範圍內，{{entity}} 不對間接、附帶、特殊或後果性損害，以及利潤或資料損失負責。對於任何請求，我們的全部責任以請求發生前十二個月內您已支付的金額為限。

## 終止

您可隨時停止使用本服務。如發生重大違約、違法使用或法律要求，我們得終止您的存取權限。費用、免責與責任限制條款於終止後繼續有效。

## 聯絡方式

有關本條款的問題，請聯絡：{{contact_email}}。`

const legalPrivacyZhTW = `## 適用範圍

本政策說明 {{entity}} 在您使用本服務時如何蒐集、使用、分享及保護個人資料。

## 我們蒐集的資料

- 帳戶資料：使用者名稱、顯示名稱、電子郵件，以及您主動連結的登入方式。
- 使用資料：請求紀錄、模型名稱、Token 數量、時間戳與帳務紀錄。
- 技術資料：IP 位址、裝置與瀏覽器類型、安全日誌。
- 您提交的內容：提示詞、檔案及生成結果，僅用於完成您的請求。

## 資料的使用

我們使用個人資料來提供並保障本服務、計量並結算用量、防範濫用與詐欺、排除故障以及履行法律義務。我們不會販售個人資料。

## 分享

我們僅在完成請求所必要的範圍內向基礎設施與模型服務商提供資料，向支付服務商提供完成支付所需資訊，並於法律要求時向主管機關提供。服務商負有契約所定的資料保護義務。

## 保存期間

帳務與安全紀錄依法律要求的期間保存並用於爭議處理。請求內容僅於提供服務與排除問題所需的期間內保存，或依管理員的設定保存。

## 您的權利

依您所在地的法律，您可能有權查閱、更正、匯出或刪除個人資料，或反對某些處理。請透過 {{contact_email}} 行使上述權利。

## 安全

我們透過存取控制、傳輸加密與監控保護資料。任何系統都無法絕對安全；如發現疑似問題，請告知 {{contact_email}}。

## 變更

我們可能更新本政策並於本頁面公告。更新後繼續使用本服務，即表示您接受修訂後的政策。`
